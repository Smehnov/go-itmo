package memory_test

import (
	"context"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"github.com/stretchr/testify/require"
)

func TestConcurrentStatusUpdate(t *testing.T) {
	ctx := context.Background()
	repo := memory.NewOrderRepository()
	o, err := repo.Create(ctx, order.Order{Status: order.StatusNew})
	require.NoError(t, err)

	results := make(chan error, 2)
	for _, status := range []order.Status{order.StatusProcessing, order.StatusCancelled} {
		go func() {
			results <- repo.UpdateStatus(ctx, o.ID, order.StatusNew, order.StatusChange{Status: status})
		}()
	}
	require.ElementsMatch(t, []error{nil, order.ErrInvalidStatusTransition}, []error{<-results, <-results})

	got, err := repo.GetByID(ctx, o.ID)
	require.NoError(t, err)
	history, err := repo.History(ctx, o.ID)
	require.NoError(t, err)
	require.Len(t, history, 2)
	require.Equal(t, got.Status, history[1].Status)
}
