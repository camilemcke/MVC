
package main

import (
    "context"
    "os"

    "backend/models"
    pb "backend/proto_gen"

    "google.golang.org/grpc/codes"
    "google.golang.org/grpc/status"
    "encoding/json"
    "time"
    "strconv"
    "backend/events"
    "github.com/segmentio/kafka-go"
    "github.com/google/uuid"
)

type ProductGRPCServer struct {
    pb.UnimplementedProductServiceServer
    ProductModel *models.ProductModel
    Producer     *kafka.Writer
}

func (s *ProductGRPCServer) GetProduct(
    ctx context.Context,
    req *pb.GetProductRequest,
) (*pb.GetProductResponse, error) {

    product, err := s.ProductModel.GetByID(int(req.Id))
    if err != nil {
        return nil, status.Error(codes.NotFound, err.Error())
    }

    
    event := events.ProductConsulted{
        EventID:     uuid.NewString(),
        ProductID:   product.ID,
        SKU:         product.SKU,
        Instance:    os.Getenv("INSTANCE_NAME"),
        ConsultedAt: time.Now().UTC(),
    }

    payload, err := json.Marshal(event)
    if err != nil {
        return nil, status.Error(codes.Internal, "error creating event")
    }

    err = s.Producer.WriteMessages(ctx, kafka.Message{
        Key:   []byte(strconv.Itoa(product.ID)),
        Value: payload,
    })

    if err != nil {
        return nil, status.Error(codes.Unavailable, "error publishing Kafka event")
    }


    return &pb.GetProductResponse{
        Id:       int32(product.ID),
        Sku:      product.SKU,
        Name:     product.Name,
        Brand:    product.Brand,
        Instance: os.Getenv("INSTANCE_NAME"),
    }, nil
}
