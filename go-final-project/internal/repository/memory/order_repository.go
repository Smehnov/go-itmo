package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu      sync.RWMutex
	orders  []order.Order
	history map[int64][]order.StatusChange
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{history: make(map[int64][]order.StatusChange)}
}

func cloneOrder(o order.Order) order.Order {
	o.Items = slices.Clone(o.Items)
	return o
}

func (r *OrderRepository) Create(_ context.Context, o order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	o.ID = int64(len(r.orders) + 1)
	r.orders = append(r.orders, cloneOrder(o))
	r.history[o.ID] = []order.StatusChange{{Status: o.Status, ChangedAt: o.CreatedAt}}
	return o, nil
}

func (r *OrderRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if id < 1 || id > int64(len(r.orders)) {
		return order.Order{}, order.ErrOrderNotFound
	}
	return cloneOrder(r.orders[id-1]), nil
}

func (r *OrderRepository) List(_ context.Context) ([]order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	orders := make([]order.Order, len(r.orders))
	for i, o := range r.orders {
		orders[i] = cloneOrder(o)
	}
	return orders, nil
}

func (r *OrderRepository) UpdateStatus(_ context.Context, id int64, from order.Status, change order.StatusChange) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if id < 1 || id > int64(len(r.orders)) {
		return order.ErrOrderNotFound
	}
	if r.orders[id-1].Status != from {
		return order.ErrInvalidStatusTransition
	}
	r.orders[id-1].Status = change.Status
	r.history[id] = append(r.history[id], change)
	return nil
}

func (r *OrderRepository) History(_ context.Context, id int64) ([]order.StatusChange, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	history, ok := r.history[id]
	if !ok {
		return nil, order.ErrOrderNotFound
	}
	return slices.Clone(history), nil
}
