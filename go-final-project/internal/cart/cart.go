package cart

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Server struct {
	pb.UnimplementedCartServer
	catalog pb.CatalogClient
	mu      sync.Mutex
	carts   map[string][]*pb.CartItem
}

func New(catalog pb.CatalogClient) *Server {
	return &Server{catalog: catalog, carts: make(map[string][]*pb.CartItem)}
}

func (s *Server) GetCart(_ context.Context, req *pb.CartRequest) (*pb.CartContents, error) {
	if req.UserId == "" {
		return nil, status.Error(codes.InvalidArgument, "user required")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return &pb.CartContents{Items: slices.Clone(s.carts[req.UserId])}, nil
}

func (s *Server) SetItem(ctx context.Context, req *pb.SetItemRequest) (*pb.CartContents, error) {
	if req.UserId == "" || req.ProductId <= 0 || req.Quantity == nil || req.GetQuantity() < 0 {
		return nil, status.Error(codes.InvalidArgument, "invalid cart item")
	}
	product, err := s.catalog.GetProduct(ctx, &pb.ProductRequest{Id: req.ProductId})
	if err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.carts[req.UserId]
	i := slices.IndexFunc(items, func(item *pb.CartItem) bool { return item.Product.Id == req.ProductId })
	if req.GetQuantity() == 0 {
		if i >= 0 {
			items = slices.Delete(items, i, i+1)
		}
	} else {
		item := &pb.CartItem{Product: product, Quantity: req.GetQuantity()}
		if i < 0 {
			items = append(items, item)
		} else {
			items[i] = item
		}
	}
	s.carts[req.UserId] = items
	return &pb.CartContents{Items: slices.Clone(items)}, nil
}
