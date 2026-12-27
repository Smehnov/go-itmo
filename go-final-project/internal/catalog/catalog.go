package catalog

import (
	"context"

	"example.com/order-service/internal/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type Server struct {
	pb.UnimplementedCatalogServer
}

var products = []*pb.Product{
	{Id: 1, Name: "Keyboard", Price: 150000},
	{Id: 2, Name: "Mouse", Price: 50000},
}

func (Server) ListProducts(context.Context, *emptypb.Empty) (*pb.ProductList, error) {
	return &pb.ProductList{Products: products}, nil
}

func (Server) GetProduct(_ context.Context, req *pb.ProductRequest) (*pb.Product, error) {
	for _, product := range products {
		if product.Id == req.Id {
			return product, nil
		}
	}
	return nil, status.Error(codes.NotFound, "product not found")
}
