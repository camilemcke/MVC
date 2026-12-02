
package main

import (
    "encoding/json"
    "fmt"
    "log"
    "net/http"
    "os"
    "sync"
    "time"
    pb "load-balancer/proto_gen"
    "context"
    "strconv"

    "google.golang.org/grpc"
    "google.golang.org/grpc/credentials/insecure"

    "crypto/tls"
    "crypto/x509"

    "google.golang.org/grpc/credentials"
    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/propagation"
    "google.golang.org/grpc/metadata"
)

type ConsulService struct {
    Service struct {
        Address string `json:"Address"`
        Port    int    `json:"Port"`
    } `json:"Service"`
}

type LoadBalancer struct {
    current int
    mu      sync.Mutex
    client  *http.Client
}

func (lb *LoadBalancer) getHealthyServers() ([]string, error) {


    if os.Getenv("K8S_PRODUCTS_GRPC_ADDR") != "" {
        return []string{os.Getenv("K8S_PRODUCTS_GRPC_ADDR")}, nil
    }

    consulAddress := os.Getenv("CONSUL_HTTP_ADDR")
    if consulAddress == "" {
        consulAddress = "http://consul:8500"
    }

    endpoint := consulAddress + "/v1/health/service/products?passing=true"

    response, err := lb.client.Get(endpoint)
    if err != nil {
        return nil, err
    }
    defer response.Body.Close()

    if response.StatusCode != http.StatusOK {
        return nil, fmt.Errorf("Consul returned status %d", response.StatusCode)
    }

    var services []ConsulService

    if err := json.NewDecoder(response.Body).Decode(&services); err != nil {
        return nil, err
    }

    servers := make([]string, 0, len(services))

    for _, service := range services {
        if service.Service.Address == "" || service.Service.Port == 0 {
            continue
        }

        address := fmt.Sprintf(
            "%s:%d",
            service.Service.Address,
            50051,
        )

        servers = append(servers, address)
    }

    return servers, nil
}

func (lb *LoadBalancer) nextServer(servers []string) string {
    lb.mu.Lock()
    defer lb.mu.Unlock()

    server := servers[lb.current%len(servers)]
    lb.current++

    return server
}


func (lb *LoadBalancer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
    if r.URL.Path == "/health" {
        w.WriteHeader(http.StatusOK)
        w.Write([]byte("load balancer alive"))
        return
    }

    if r.URL.Path != "/product" {
        http.NotFound(w, r)
        return
    }

    id, err := strconv.Atoi(r.URL.Query().Get("id"))
    if err != nil {
        http.Error(w, "invalid id", http.StatusBadRequest)
        return
    }

    servers, err := lb.getHealthyServers()
    if err != nil {
        log.Println("Error querying Consul:", err)
        http.Error(w, "service discovery unavailable", http.StatusServiceUnavailable)
        return
    }

    if len(servers) == 0 {
        http.Error(w, "no healthy product servers available", http.StatusServiceUnavailable)
        return
    }

    target := lb.nextServer(servers)


    traceCtx, span := otel.Tracer("beauty-load-balancer").Start(
        r.Context(),
        "GET /product",
    )
    defer span.End()

    ctx, cancel := context.WithTimeout(traceCtx, 5*time.Second)
    defer cancel()



    creds, err := grpcTransportCredentials()
    if err != nil {
        log.Println("Error configurando credenciales gRPC:", err)
        http.Error(w, "error de configuraciÃ³n mTLS", http.StatusInternalServerError)
        return
    }

    conn, err := grpc.DialContext(
        ctx,
        target,
        grpc.WithTransportCredentials(creds),
        grpc.WithBlock(),
    )

    if err != nil {
        log.Println("gRPC connection error:", err)
        http.Error(w, "backend unavailable", http.StatusBadGateway)
        return
    }
    defer conn.Close()

    client := pb.NewProductServiceClient(conn)

    carrier := propagation.MapCarrier{}
    otel.GetTextMapPropagator().Inject(ctx, carrier)

    ctx = metadata.AppendToOutgoingContext(
        ctx,
        "traceparent",
        carrier.Get("traceparent"),
    )


    product, err := client.GetProduct(ctx, &pb.GetProductRequest{
        Id: int32(id),
    })
    if err != nil {
        log.Println("gRPC error:", err)
        http.Error(w, "error getting product", http.StatusBadGateway)
        return
    }

    log.Printf("gRPC request -> %s", target)

    w.Header().Set("Content-Type", "application/json")
    w.Header().Set("X-Instance", product.Instance)

    json.NewEncoder(w).Encode(map[string]interface{}{
        "id":    product.Id,
        "sku":   product.Sku,
        "name":  product.Name,
        "brand": product.Brand,
    })
}


func grpcTransportCredentials() (credentials.TransportCredentials, error) {
    // Mantener compatibilidad con Docker Compose.
    if os.Getenv("GRPC_MTLS_ENABLED") != "true" {
        return insecure.NewCredentials(), nil
    }

    caCert, err := os.ReadFile("/etc/ssl/certs/grpc/ca.crt")
    if err != nil {
        return nil, err
    }

    caPool := x509.NewCertPool()
    if !caPool.AppendCertsFromPEM(caCert) {
        return nil, fmt.Errorf("no se pudo cargar el certificado CA")
    }

    clientCert, err := tls.LoadX509KeyPair(
        "/etc/ssl/certs/grpc/tls.crt",
        "/etc/ssl/certs/grpc/tls.key",
    )
    if err != nil {
        return nil, err
    }

    return credentials.NewTLS(&tls.Config{
        RootCAs:      caPool,
        Certificates: []tls.Certificate{clientCert},
        ServerName:   "products",
        MinVersion:   tls.VersionTLS13,
    }), nil
}



func main() {

    shutdownTracer, err := initTracer(context.Background())
    if err != nil {
        log.Fatal("Error al iniciar OpenTelemetry:", err)
    }
    defer shutdownTracer(context.Background())

    log.Println("OpenTelemetry inicializado")

    lb := &LoadBalancer{
        client: &http.Client{
            Timeout: 3 * time.Second,
        },
    }


    mux := http.NewServeMux()

    mux.Handle("/metrics", metricsHandler())

    mux.Handle("/", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        recordProductMetrics(w, r, lb)
    }))

    log.Println("load balancer listening on :8080")
    log.Fatal(http.ListenAndServe(":8080", mux))

}
