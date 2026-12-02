
package main

import (
    "net/http"
    "strconv"
    "time"

    "github.com/prometheus/client_golang/prometheus"
    "github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
    productRequests = prometheus.NewCounterVec(
        prometheus.CounterOpts{
            Name: "beauty_product_requests_total",
            Help: "Total de consultas de productos",
        },
        []string{"status"},
    )

    productDuration = prometheus.NewHistogram(
        prometheus.HistogramOpts{
            Name:    "beauty_product_request_duration_seconds",
            Help:    "Duracion de las consultas de productos",
            Buckets: prometheus.DefBuckets,
        },
    )
)

func init() {
    prometheus.MustRegister(productRequests, productDuration)
}

func metricsHandler() http.Handler {
    return promhttp.Handler()
}

func recordProductMetrics(w http.ResponseWriter, r *http.Request, next http.Handler) {
    if r.URL.Path != "/product" {
        next.ServeHTTP(w, r)
        return
    }

    start := time.Now()
    recorder := &statusRecorder{
        ResponseWriter: w,
        status:         http.StatusOK,
    }

    next.ServeHTTP(recorder, r)

    productRequests.WithLabelValues(
        strconv.Itoa(recorder.status),
    ).Inc()

    productDuration.Observe(time.Since(start).Seconds())
}

type statusRecorder struct {
    http.ResponseWriter
    status int
}

func (r *statusRecorder) WriteHeader(status int) {
    r.status = status
    r.ResponseWriter.WriteHeader(status)
}
