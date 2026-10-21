
package main

import (
    "context"
    "os"

    "backend/models"
    pb "backend/proto_gen"

    "google.golang.org/grpc/codes"
    "google.golang.org/grpc/status"
)

type ProductGRPCServer struct {
    pb.UnimplementedProductServiceServer
    ProductModel *models.ProductModel
}

func (s *ProductGRPCServer) GetProduct(
    ctx context.Context,
    req *pb.GetProductRequest,
) (*pb.GetProductResponse, error) {

    product, err := s.ProductModel.GetByID(int(req.Id))
    if err != nil {
        return nil, status.Error(codes.NotFound, err.Error())
    }

    return &pb.GetProductResponse{
        Id:       int32(product.ID),
        Sku:      product.SKU,
        Name:     product.Name,
        Brand:    product.Brand,
        Instance: os.Getenv("INSTANCE_NAME"),
    }, nil
}
