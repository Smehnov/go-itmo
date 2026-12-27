package main

import (
	"log"
	"os"

	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/rpc"
	"google.golang.org/grpc"
)

func main() {
	conn, err := rpc.Connect(os.Getenv("CATALOG_ADDR"))
	if err != nil {
		log.Fatal(err)
	}
	defer conn.Close()
	server := grpc.NewServer()
	pb.RegisterCartServer(server, cart.New(pb.NewCatalogClient(conn)))
	if err := rpc.Serve(server, "127.0.0.1:50052"); err != nil {
		log.Fatal(err)
	}
}
