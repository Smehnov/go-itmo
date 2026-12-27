package postgres_test

import (
	"context"
	"database/sql"
	"os"
	"slices"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/postgres"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestPostgres(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL tests")
	}
	db, err := sql.Open("postgres", url)
	require.NoError(t, err)
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var name string
	require.NoError(t, db.QueryRowContext(ctx, "SELECT current_database()").Scan(&name))
	require.Equal(t, "orders_test", name, "use a separate test database")

	exec := func(t *testing.T, query string) {
		t.Helper()
		_, err := db.ExecContext(ctx, query)
		require.NoError(t, err)
	}
	// Keep migrations and test data in a private schema on the test connection.
	exec(t, "CREATE SCHEMA orders_integration")
	defer func() {
		_, err := db.Exec("DROP SCHEMA orders_integration CASCADE")
		require.NoError(t, err)
	}()
	exec(t, "SET search_path TO orders_integration")
	migrate := func(direction string) {
		t.Helper()
		script, err := os.ReadFile("../../../migrations/000001_orders." + direction + ".sql")
		require.NoError(t, err)
		exec(t, string(script))
	}
	migrate("up")
	migrate("down")
	migrate("up")
	repo := postgres.NewOrderRepository(db)
	input := order.Order{
		Status:     order.StatusNew,
		CreatedAt:  time.Now().UTC().Truncate(time.Microsecond),
		TotalPrice: 25,
		Items:      []order.Item{{Name: "a", Quantity: 2, Price: 10}, {Name: "b", Quantity: 1, Price: 5}},
	}

	t.Run("rollback on second item", func(t *testing.T) {
		invalid := input
		invalid.Items = slices.Clone(input.Items)
		invalid.Items[1].Quantity = 0
		_, err := repo.Create(ctx, invalid)
		require.ErrorContains(t, err, "order_items_quantity_check")
		var count int
		require.NoError(t, db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM orders)
			+ (SELECT count(*) FROM order_items) + (SELECT count(*) FROM status_history)`).Scan(&count))
		require.Zero(t, count)
	})

	created, err := repo.Create(ctx, input)
	require.NoError(t, err)
	list, err := repo.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{created}, list)
	change := order.StatusChange{Status: order.StatusProcessing, ChangedAt: created.CreatedAt.Add(time.Second)}

	t.Run("rollback on history failure", func(t *testing.T) {
		exec(t, "ALTER TABLE status_history ADD CONSTRAINT reject_processing CHECK (status <> 'processing')")
		defer exec(t, "ALTER TABLE status_history DROP CONSTRAINT reject_processing")
		err := repo.UpdateStatus(ctx, created.ID, created.Status, change)
		require.ErrorContains(t, err, "reject_processing")
		got, err := repo.GetByID(ctx, created.ID)
		require.NoError(t, err)
		require.Equal(t, created, got)
	})

	require.NoError(t, repo.UpdateStatus(ctx, created.ID, created.Status, change))
	require.ErrorIs(t, repo.UpdateStatus(ctx, created.ID, created.Status, change), order.ErrInvalidStatusTransition)
	got, err := repo.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, change.Status, got.Status)
	history, err := repo.History(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, []order.StatusChange{{Status: order.StatusNew, ChangedAt: created.CreatedAt}, change}, history)
	_, err = repo.History(ctx, 0)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = repo.GetByID(ctx, 0)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	cancel()
	_, err = repo.List(ctx)
	require.ErrorIs(t, err, context.Canceled)
}
