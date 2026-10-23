
package events

import "time"

const (
    TopicProductConsulted = "products.consulted"
    GroupAnalytics = "analytics-service"
)

type ProductConsulted struct {
    EventID     string    `json:"event_id"`
    ProductID   int       `json:"product_id"`
    SKU         string    `json:"sku"`
    Instance    string    `json:"instance"`
    ConsultedAt time.Time `json:"consulted_at"`
}
