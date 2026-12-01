# Beauty Source Inteligencia de inventario

Un sistema distribuido para consultar productos, inventario y mÃ©tricas de Beauty Source, la empresa en la que trabajo actualmente. Ya se que no es un tema de ciberseguridad pero prefiero hacerlo con algo que si me interese aplicando lo que vimos

## Ejecutar el proyecto

```bash
docker compose up --build
```

- Frontend: http://localhost:8081
- Middleware: http://localhost:8082
- PostgreSQL: localhost:5432

## Arquitectura

Cada servicio en su propio contenedor de Docker

- *Frontend:* ver mÃ©tricas y consultar productos
- *Middleware:* tomas las peticiones y las redirige al servicio que le toca
- *Products:* informaciÃ³n de los productos
- *Inventory:* existencias de cada producto
- *Analytics:* indicadores de inventario, acÃ¡ esta lo realmente Ãºtil para la empresa, ahorita es muy sencillo
- *Load Balancer* reparte las peticiones de productos entre dos instancias (2 backends), con esta aplicaciÃ³n tan sencilla no aplicarÃ­a pero en producciÃ³n si
- *PostgreSQL:* base de datos de productos e inventario


```text
Frontend
   |
   v
Middleware
   |
   +---- /product ----> Load Balancer ----> backend-1
   |                         |
   |                         +------------> backend-2
   |
   +---- /inventory --> Inventory
   |
   +---- /analytics --> Analytics
                              |
                              v
                          PostgreSQL
```

## Service Discovery

No quise meter algo complicado sino que usa el DNS interno de Docker Compose como para Service Discovery.

Cada servicio se comunica usando sus dentro de la red de Docker. AsÃ­:

```text
http://inventory:8080
http://analytics:8080
http://load-balancer:8080
```

No usa direcciones IP fijas sino que Docker resuelve automÃ¡ticamente el nombre de cada servicio a la direcciÃ³n que le corresponde en la red

## Load Balancing

Load balancing aplicado a consultas de productos con dos instancias de backend en contenedores separados. Alterna entre 1 y 2

```text
PeticiÃ³n 1 -> backend-1
PeticiÃ³n 2 -> backend-2
PeticiÃ³n 3 -> backend-1
PeticiÃ³n 4 -> backend-2
```
## EjecuciÃ³n automatizada

En Windows, el proyecto tambiÃ©n puede iniciarse automÃ¡ticamente con el siguiente comando:

```powershell
.\inicio.ps1
```

El script levanta los contenedores, dice si ya iniciaron los servicios y verifica automÃ¡ticamente que cada uno funciona (Middleware, Products, Inventory y Analytics).

## Nginx Reverse Proxy y Load Balancer

Se agregÃ³ Nginx como Reverse Proxy y Load Balancer, Nginx se ejecuta en un contenedor independiente y recibe las peticiones del frontend en el puerto 8083

SegÃºn la ruta dirige las peticiones a los microservicios:

- `/product` â†’ Products
- `/inventory` â†’ Inventory
- `/analytics` â†’ Analytics

Para Products se configuraron dos (`backend-1` y `backend-2`). Nginx distribuye las solicitudes con Round Robin, alternando entre ambas. La configuraciÃ³n estÃ¡ en la carpeta `nginx-gateway`

### Arquitectura

```text
Frontend (8081)
      |
      v
Nginx Gateway (8083)
      |
      |--- /product ---> backend-1
      |             |
      |             +--> backend-2
      |
      |--- /inventory --> Inventory
      |
      +--- /analytics --> Analytics
```

Los microservicios utilizan PostgreSQL como base de datos

no quitÃ© el Middleware y el Load Balancer de antes aunque ya no se usan.

### Pruebas

probÃ© con solicitudes HTTP a Products, Inventory y Analytics. TambiÃ©n se realizaron seis solicitudes consecutivas a Products, verificando que Nginx manda las peticiones entre `backend-1` y `backend-2`.


## ImplementaciÃ³n de GRPC y Protobuf

Se implementÃ³ gRPC con Protocol Buffers para que se puedieran comunicar el load balancer y los backends

### Arquitectura

Frontend â†’ Nginx Gateway (HTTP) â†’ Load Balancer â†’ gRPC â†’ backend-1 / backend-2 â†’ PostgreSQL

- El Load Balancer consulta Consul para descubrir la salud de los backends
- Sigue usando Round Robin para distribuir solicitudes
- Los backends utilizan HTTP en el puerto 8080 y gRPC en el 50051
- `proto/products.proto` define el servicio `ProductService` y el mÃ©todo `GetProduct`
- Se utiliza Protobuf para enviar el ID del producto y recibir sus datos

### Pruebas con grpcurl


**1. Listar servicios GRPC**

```powershell
grpcurl -plaintext localhost:50051 list
```
Se identificÃ³ `ProductService` y los servicios de GRPC

**2. Consultar backend-1**

```powershell
grpcurl -plaintext -d '{\"id\":3}' localhost:50051 ProductService/GetProduct
```

producto ID 3, SKU 91008.0, marca Ouidad e instancia `backend-1`

**3. Consultar backend-2**

```powershell
grpcurl -plaintext -d '{\"id\":3}' localhost:50052 ProductService/GetProduct
```

Mismo producto con la instancia `backend-2`

### Prueba de balanceo con GRPC

Se realizaron seis solicitudes seguidas a `http://localhost:8083/product?id=3`

Resultados:

| Solicitud | HTTP | Backend |
|---|---|---|
| 1 | 200 | backend-1 |
| 2 | 200 | backend-2 |
| 3 | 200 | backend-1 |
| 4 | 200 | backend-2 |
| 5 | 200 | backend-1 |
| 6 | 200 | backend-2 |

Los registros del Load Balancer confirman que se mandan con GRPC al puerto 50051

### Prueba de tolerancia a fallos

Se detuvo `backend-2` con:

```powershell
docker compose stop backend-2
```

4 solicitudes nuevas y todas responden HTTP 200 desde `backend-1`

Se vuelve a iniciar `backend-2`

```powershell
docker compose start backend-2
```

Los registros confirman su registro automÃ¡tico en Consul y el inicio del servidor GRPC


## ImplementaciÃ³n de Apache Kafka

Se implementÃ³ Apache Kafka para permitir la comunicaciÃ³n asÃ­ncrona entre los microservicios de Beauty Source


### Arquitectura

```text
Backend-1 / Backend-2
        |
        | Publican eventos
        v
Kafka: products.consulted
        |
        v
     Analytics

Inventory
        |
        | Publica eventos
        v
Kafka: inventory.consulted
        |
        v
     Analytics
```



### TÃ³picos

| TÃ³pico | Particiones | ReplicaciÃ³n | Productor | Consumidor |
|---|---|---|---|---|
| products.consulted | 3 | 1 | Products | Analytics |
| inventory.consulted | 3 | 1 | Inventory | Analytics |


### Productores

**Products:** cuando se consulta un producto mediante GRPC, publica un evento que contiene `event_id`, `product_id`, `sku`, `instance` y `consulted_at`

**Inventory:** cuando se consulta el inventario de un producto mediante HTTP, publica un evento con `event_id`, `product_id`, `stock` y `consulted_at`


### Consumidores

Analytics utiliza dos consumidores independientes:

- `analytics-service`: consume `products.consulted`
- `analytics-inventory-service`: consume `inventory.consulted`


### Pruebas realizadas

**1. Consultar productos mediante GRPC**

```powershell
grpcurl -plaintext -d '{\"id\":3}' localhost:50051 ProductService/GetProduct
```

Resultado: producto 3 desde backend-1 y se publicÃ³ un evento en `products.consulted`

**2. Consultar inventario mediante HTTP**

```powershell
Invoke-RestMethod -Uri "http://localhost:8083/inventory?id=3"
```

Resultado:

- Product ID: 3
- Entradas: 153
- Salidas: 8
- Stock: 145

Se publicÃ³ un evento en `inventory.consulted`

**3. Verificar mensajes en Kafka**

```powershell
docker exec mvc-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:9092 --list
```

Ambos tÃ³picos

Para leer los eventos:

```powershell
docker exec mvc-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic products.consulted --from-beginning --timeout-ms 10000
```

```powershell
docker exec mvc-kafka /opt/kafka/bin/kafka-console-consumer.sh --bootstrap-server localhost:9092 --topic inventory.consulted --from-beginning --timeout-ms 10000
```

**4. Verificar los consumidores en Analytics**

```powershell
docker compose logs --tail=15 analytics
```

Analytics pudo recuperar mensajes publicados antes de iniciar sus consumidores


Entrega final
---

## Despliegue en Kubernetes

El proyecto Beauty Source Inventory Intelligence tambiÃ©n
funciona en un clÃºster local de Kubernetes utilizando Minikube.

### Componentes

- Frontend: interfaz web servida mediante Nginx
- Gateway: distribuye las solicitudes HTTP
- Load Balancer: realiza consultas a Products mediante gRPC con mTLS
- Products: 3 rÃ©plicas para consultar informaciÃ³n de productos
- Inventory: 3 rÃ©plicas para consultar existencias
- Analytics: 3 rÃ©plicas para consultar indicadores de inventario
- PostgreSQL: base de datos de productos e inventario
- Kafka: comunicaciÃ³n asÃ­ncrona mediante eventos
- Jaeger: visualizaciÃ³n de trazas generadas con OpenTelemetry

### Arquitectura

Frontend
   |
   v
Nginx Gateway
   |
   +-- /product --> Load Balancer --gRPC/mTLS--> Products (3 rÃ©plicas)
   |
   +-- /inventory -----------------------------> Inventory (3 rÃ©plicas)
   |
   +-- /analytics -----------------------------> Analytics (3 rÃ©plicas)

Products, Inventory y Analytics consultan PostgreSQL

Products e Inventory publican eventos en Kafka
Analytics consume los eventos de Kafka

Inventory envÃ­a trazas a Jaeger

### Observabilidad

- Logs: kubectl logs
- MÃ©tricas de recursos: kubectl top pods
- Trazas: OpenTelemetry y Jaeger
