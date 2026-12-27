package main

import (
	"log"

	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/rpc"
	"google.golang.org/grpc"
)

func main() {
	server := grpc.NewServer()
	pb.RegisterCatalogServer(server, catalog.Server{})
	if err := rpc.Serve(server, "127.0.0.1:50051"); err != nil {
		log.Fatal(err)
	}
}
