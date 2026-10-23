
package events

import "time"

const TopicInventoryConsulted = "inventory.consulted"

type InventoryConsulted struct {
    EventID     string    `json:"event_id"`
    ProductID   int       `json:"product_id"`
    Stock       int       `json:"stock"`
    ConsultedAt time.Time `json:"consulted_at"`
}
