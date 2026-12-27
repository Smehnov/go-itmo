package handler_test

import (
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"testing"

	"example.com/order-service/internal/cart"
	"example.com/order-service/internal/catalog"
	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/rpc"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

func startRPC(t *testing.T, server *grpc.Server) *grpc.ClientConn {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go server.Serve(listener)
	t.Cleanup(server.Stop)
	conn, err := rpc.Connect(listener.Addr().String())
	require.NoError(t, err)
	t.Cleanup(func() { conn.Close() })
	return conn
}

func TestShopGateway(t *testing.T) {
	products := grpc.NewServer()
	pb.RegisterCatalogServer(products, catalog.Server{})
	catalogClient := pb.NewCatalogClient(startRPC(t, products))
	carts := grpc.NewServer()
	pb.RegisterCartServer(carts, cart.New(catalogClient))
	cartClient := pb.NewCartClient(startRPC(t, carts))

	router := handler.NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.Default())
	require.NoError(t, handler.RegisterShop(router, catalogClient, cartClient, "test"))
	list := request(t, router, "GET", "/api/v1/catalog", "", 200)
	require.JSONEq(t, `[{"id":1,"name":"Keyboard","price":150000},{"id":2,"name":"Mouse","price":50000}]`, list)

	const login = "/api/v1/auth/login"
	const basket = "/api/v1/cart"
	const item = basket + "/items/1"
	request(t, router, "GET", basket, "", 401)
	request(t, router, "PUT", item, `{"quantity":1}`, 401)
	request(t, router, "POST", login, `{"username":"demo","password":"wrong"}`, 401)
	result := request(t, router, "POST", login, `{"username":"demo","password":"test"}`, 200)
	var auth struct{ Token string }
	require.NoError(t, json.Unmarshal([]byte(result), &auth))
	require.NotEmpty(t, auth.Token)
	signed := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+auth.Token)
		router.ServeHTTP(w, r)
	})

	request(t, signed, "PUT", item, `{}`, 400)
	request(t, signed, "PUT", item, `{"quantity":-1}`, 400)
	request(t, signed, "PUT", item, `{"quantity":1,"price":5}`, 400)
	request(t, signed, "PUT", basket+"/items/999", `{"quantity":1}`, 404)
	request(t, signed, "PUT", item, `{"quantity":1}`, 200)
	request(t, signed, "PUT", item, `{"quantity":2}`, 200)
	contents := request(t, signed, "GET", basket, "", 200)
	require.JSONEq(t, `{"items":[{"name":"Keyboard","price":150000,"quantity":2}]}`, contents)
	other, err := cartClient.GetCart(t.Context(), &pb.CartRequest{UserId: "other"})
	require.NoError(t, err)
	require.Empty(t, other.Items)
	created := request(t, router, "POST", orders, contents, 201)
	require.Contains(t, created, `"total_price":300000`)
	require.JSONEq(t, `{"items":[]}`, request(t, signed, "PUT", item, `{"quantity":0}`, 200))
	require.JSONEq(t, `{"items":[]}`, request(t, signed, "GET", basket, "", 200))
	auth.Token += "invalid"
	request(t, signed, "GET", basket, "", 401)
	products.Stop()
	request(t, router, "GET", "/api/v1/catalog", "", 503)
}
