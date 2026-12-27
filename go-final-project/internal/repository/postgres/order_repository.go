package postgres

import (
	"context"
	"database/sql"

	"example.com/order-service/internal/order"
)

type OrderRepository struct{ db *sql.DB }

func NewOrderRepository(db *sql.DB) *OrderRepository { return &OrderRepository{db: db} }

func (r *OrderRepository) Create(ctx context.Context, o order.Order) (order.Order, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx, `INSERT INTO orders (total_price, status, created_at)
		VALUES ($1, $2, $3) RETURNING id`, o.TotalPrice, o.Status, o.CreatedAt).Scan(&o.ID)
	if err != nil {
		return order.Order{}, err
	}
	for _, item := range o.Items {
		_, err = tx.ExecContext(ctx, `INSERT INTO order_items (order_id, name, quantity, price)
			VALUES ($1, $2, $3, $4)`, o.ID, item.Name, item.Quantity, item.Price)
		if err != nil {
			return order.Order{}, err
		}
	}
	first := order.StatusChange{Status: o.Status, ChangedAt: o.CreatedAt}
	if err := addHistory(ctx, tx, o.ID, first); err != nil {
		return order.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return o, nil
}

func addHistory(ctx context.Context, tx *sql.Tx, id int64, change order.StatusChange) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO status_history (order_id, status, changed_at)
		VALUES ($1, $2, $3)`, id, change.Status, change.ChangedAt)
	return err
}

func (r *OrderRepository) UpdateStatus(ctx context.Context, id int64, from order.Status, change order.StatusChange) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Another request may have changed the status after service validation.
	result, err := tx.ExecContext(ctx, `UPDATE orders SET status = $1
		WHERE id = $2 AND status = $3`, change.Status, id, from)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return order.ErrInvalidStatusTransition
	}
	if err := addHistory(ctx, tx, id, change); err != nil {
		return err
	}
	return tx.Commit()
}

const selectOrders = `SELECT o.id, o.total_price, o.status, o.created_at, i.name, i.quantity, i.price
	FROM orders o JOIN order_items i ON i.order_id = o.id`

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	orders, err := r.queryOrders(ctx, selectOrders+" WHERE o.id = $1 ORDER BY i.id", id)
	if err != nil {
		return order.Order{}, err
	}
	if len(orders) == 0 {
		return order.Order{}, order.ErrOrderNotFound
	}
	return orders[0], nil
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	return r.queryOrders(ctx, selectOrders+" ORDER BY o.id, i.id")
}

func (r *OrderRepository) queryOrders(ctx context.Context, query string, args ...any) ([]order.Order, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := []order.Order{}
	for rows.Next() {
		var o order.Order
		var item order.Item
		err := rows.Scan(&o.ID, &o.TotalPrice, &o.Status, &o.CreatedAt,
			&item.Name, &item.Quantity, &item.Price)
		if err != nil {
			return nil, err
		}
		if len(orders) == 0 || orders[len(orders)-1].ID != o.ID {
			o.CreatedAt = o.CreatedAt.UTC()
			orders = append(orders, o)
		}
		current := &orders[len(orders)-1]
		current.Items = append(current.Items, item)
	}
	return orders, rows.Err()
}

func (r *OrderRepository) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT status, changed_at FROM status_history
		WHERE order_id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var history []order.StatusChange
	for rows.Next() {
		var change order.StatusChange
		if err := rows.Scan(&change.Status, &change.ChangedAt); err != nil {
			return nil, err
		}
		change.ChangedAt = change.ChangedAt.UTC()
		history = append(history, change)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(history) == 0 {
		return nil, order.ErrOrderNotFound
	}
	return history, nil
}
