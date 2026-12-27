package service_test

import (
	"context"
	"math"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

func TestInvalidOrder(t *testing.T) {
	ctx := context.Background()
	s := service.NewOrderService(memory.NewOrderRepository())
	for name, items := range map[string][]order.Item{
		"empty":             nil,
		"blank name":        {{Name: "  ", Quantity: 1, Price: 2}},
		"zero quantity":     {{Name: "a", Price: 2}},
		"negative quantity": {{Name: "a", Quantity: -1, Price: 2}},
		"zero price":        {{Name: "a", Quantity: 1}},
		"negative price":    {{Name: "a", Quantity: 1, Price: -2}},
		"product overflow":  {{Name: "a", Quantity: 2, Price: math.MaxInt64}},
		"sum overflow":      {{Name: "a", Quantity: 1, Price: math.MaxInt64}, {Name: "b", Quantity: 1, Price: 1}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := s.Create(ctx, order.CreateOrderInput{Items: items})
			require.ErrorIs(t, err, order.ErrInvalidOrder)
		})
	}
	orders, err := s.List(ctx)
	require.NoError(t, err)
	require.Empty(t, orders)
}

func TestCreateAndRead(t *testing.T) {
	ctx := context.Background()
	s := service.NewOrderService(memory.NewOrderRepository())
	input := order.CreateOrderInput{Items: []order.Item{
		{Name: "a", Quantity: 2, Price: 100}, {Name: "b", Quantity: 3, Price: 5},
	}}
	created, err := s.Create(ctx, input)
	require.NoError(t, err)
	require.Equal(t, int64(215), created.TotalPrice)
	require.Equal(t, order.StatusNew, created.Status)
	require.NotZero(t, created.CreatedAt)
	got, err := s.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created, got)
	orders, err := s.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{created}, orders)
	_, err = s.GetByID(ctx, 999)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = s.UpdateStatus(ctx, 999, order.StatusProcessing)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
}

func TestStatusHistory(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		path      []order.Status
		forbidden order.Status
	}{
		{[]order.Status{"new"}, "completed"},
		{[]order.Status{"new", "processing"}, "new"},
		{[]order.Status{"new", "processing", "completed"}, "cancelled"},
		{[]order.Status{"new", "processing", "cancelled"}, "completed"},
		{[]order.Status{"new", "cancelled"}, "processing"},
	} {
		t.Run(string(tc.path[len(tc.path)-1])+" to "+string(tc.forbidden), func(t *testing.T) {
			s := service.NewOrderService(memory.NewOrderRepository())
			o, err := s.Create(ctx, order.CreateOrderInput{Items: []order.Item{{Name: "a", Quantity: 1, Price: 1}}})
			require.NoError(t, err)
			for _, status := range tc.path[1:] {
				updated, err := s.UpdateStatus(ctx, o.ID, status)
				require.NoError(t, err)
				require.Equal(t, status, updated.Status)
			}
			_, err = s.UpdateStatus(ctx, o.ID, tc.forbidden)
			require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
			_, err = s.UpdateStatus(ctx, o.ID, "unknown")
			require.ErrorIs(t, err, order.ErrInvalidStatus)
			history, err := s.History(ctx, o.ID)
			require.NoError(t, err)
			require.Len(t, history, len(tc.path))
			previous := o.CreatedAt
			for i, change := range history {
				require.Equal(t, tc.path[i], change.Status)
				require.False(t, change.ChangedAt.Before(previous))
				previous = change.ChangedAt
			}
		})
	}
}
