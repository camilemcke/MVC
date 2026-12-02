
package main

import (
    "context"
    "os"

    "go.opentelemetry.io/otel"
    "go.opentelemetry.io/otel/attribute"
    "go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
    "go.opentelemetry.io/otel/sdk/resource"
    sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/propagation"
)

func initTracer(ctx context.Context) (func(context.Context) error, error) {
    // No activar Jaeger en Docker Compose.
    if os.Getenv("K8S_PRODUCTS_GRPC_ADDR") == "" {
        return func(context.Context) error { return nil }, nil
    }

    exporter, err := otlptracegrpc.New(
        ctx,
        otlptracegrpc.WithEndpoint("jaeger:4317"),
        otlptracegrpc.WithInsecure(),
    )
    if err != nil {
        return nil, err
    }

    provider := sdktrace.NewTracerProvider(
        sdktrace.WithSyncer(exporter),
        sdktrace.WithResource(resource.NewWithAttributes(
            "",
            attribute.String("service.name", "beauty-load-balancer"),
        )),
    )

    otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})

    return provider.Shutdown, nil
}
