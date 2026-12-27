package service

import (
	"context"
	"math"
	"strings"
	"time"

	"example.com/order-service/internal/order"
)

type OrderService struct {
	repository order.Repository
}

func NewOrderService(repository order.Repository) *OrderService {
	return &OrderService{repository: repository}
}

func (s *OrderService) Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error) {
	if len(input.Items) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	var total int64
	for _, item := range input.Items {
		if strings.TrimSpace(item.Name) == "" || strings.ContainsRune(item.Name, 0) ||
			item.Quantity <= 0 || item.Price <= 0 {
			return order.Order{}, order.ErrInvalidOrder
		}
		if item.Price > (math.MaxInt64-total)/int64(item.Quantity) {
			return order.Order{}, order.ErrInvalidOrder
		}
		total += item.Price * int64(item.Quantity)
	}
	return s.repository.Create(ctx, order.Order{
		Items:      input.Items,
		TotalPrice: total,
		Status:     order.StatusNew,
		CreatedAt:  time.Now().UTC().Truncate(time.Microsecond),
	})
}

func (s *OrderService) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return s.repository.GetByID(ctx, id)
}

func (s *OrderService) List(ctx context.Context) ([]order.Order, error) {
	return s.repository.List(ctx)
}

func (s *OrderService) UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error) {
	switch status {
	case order.StatusNew, order.StatusProcessing, order.StatusCompleted, order.StatusCancelled:
	default:
		return order.Order{}, order.ErrInvalidStatus
	}
	current, err := s.repository.GetByID(ctx, id)
	if err != nil {
		return order.Order{}, err
	}
	if !canTransition(current.Status, status) {
		return order.Order{}, order.ErrInvalidStatusTransition
	}
	change := order.StatusChange{Status: status, ChangedAt: time.Now().UTC()}
	if err := s.repository.UpdateStatus(ctx, id, current.Status, change); err != nil {
		return order.Order{}, err
	}
	current.Status = status
	return current, nil
}

func canTransition(from, to order.Status) bool {
	switch from {
	case order.StatusNew:
		return to == order.StatusProcessing || to == order.StatusCancelled
	case order.StatusProcessing:
		return to == order.StatusCompleted || to == order.StatusCancelled
	default:
		return false
	}
}

func (s *OrderService) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	return s.repository.History(ctx, id)
}
