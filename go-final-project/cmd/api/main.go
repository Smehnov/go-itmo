package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/rpc"
	"example.com/order-service/internal/service"
	_ "github.com/lib/pq"
)

// @title Orders API
// @version 1.0
// @description Заказы и история статусов. Цены указаны в минимальных денежных единицах.
// @produce json
// @securityDefinitions.apikey Bearer
// @in header
// @name Authorization
// @description Введите Bearer и JWT через пробел.
func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	ping, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := db.PingContext(ping); err != nil {
		return err
	}

	address := os.Getenv("HTTP_ADDR")
	if address == "" {
		address = ":8080"
	}
	catalog, err := rpc.Connect(os.Getenv("CATALOG_ADDR"))
	if err != nil {
		return err
	}
	defer catalog.Close()
	cart, err := rpc.Connect(os.Getenv("CART_ADDR"))
	if err != nil {
		return err
	}
	defer cart.Close()

	repo := postgres.NewOrderRepository(db)
	router := handler.NewRouter(service.NewOrderService(repo), logger)
	err = handler.RegisterShop(router, pb.NewCatalogClient(catalog), pb.NewCartClient(cart), os.Getenv("DEMO_PASSWORD"))
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr:              address,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	failed := make(chan error, 1)
	go func() {
		logger.Info("starting HTTP server", "address", address)
		failed <- server.ListenAndServe()
	}()
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		logger.Info("shutting down HTTP server")
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdown); err != nil {
			server.Close()
			return err
		}
		logger.Info("HTTP server stopped")
		return nil
	}
}
