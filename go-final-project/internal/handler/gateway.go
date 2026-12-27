package handler

import (
	"context"
	"crypto/rand"
	"errors"
	"net/http"
	"strconv"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/pb"
	"github.com/go-chi/chi/v5"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

type gateway struct {
	catalog  pb.CatalogClient
	cart     pb.CartClient
	password string
	key      []byte
}

func RegisterShop(r chi.Router, catalog pb.CatalogClient, cart pb.CartClient, password string) error {
	if password == "" {
		return errors.New("DEMO_PASSWORD is required")
	}
	// A new signing key invalidates demo tokens on API restart.
	key := make([]byte, 32)
	rand.Read(key)
	g := gateway{catalog: catalog, cart: cart, password: password, key: key}
	r.Post("/api/v1/auth/login", g.login)
	r.Get("/api/v1/catalog", g.listProducts)
	r.Get("/api/v1/cart", g.authorized(g.getCart))
	r.Put("/api/v1/cart/items/{id}", g.authorized(g.setItem))
	return nil
}

func rpcError(w http.ResponseWriter, err error) {
	switch status.Code(err) {
	case codes.InvalidArgument:
		writeJSON(w, 400, errorResponse{"invalid cart item", "INVALID_ITEM"})
	case codes.NotFound:
		writeJSON(w, 404, errorResponse{"product not found", "PRODUCT_NOT_FOUND"})
	case codes.Unavailable, codes.DeadlineExceeded:
		writeJSON(w, 503, errorResponse{"service unavailable", "SERVICE_UNAVAILABLE"})
	default:
		writeJSON(w, 500, internalError)
	}
}

// @Summary Получить товары каталога
// @Success 200 {array} pb.Product
// @Failure 500 {object} errorResponse
// @Failure 503 {object} errorResponse
// @Router /api/v1/catalog [get]
func (g *gateway) listProducts(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	list, err := g.catalog.ListProducts(ctx, &emptypb.Empty{})
	if err != nil {
		rpcError(w, err)
		return
	}
	writeJSON(w, 200, list.Products)
}

func writeCart(w http.ResponseWriter, cart *pb.CartContents, err error) {
	if err != nil {
		rpcError(w, err)
		return
	}
	items := make([]order.Item, 0, len(cart.Items))
	for _, item := range cart.Items {
		items = append(items, order.Item{Name: item.Product.Name, Price: item.Product.Price, Quantity: int(item.Quantity)})
	}
	writeJSON(w, 200, cartResponse{Items: items})
}

type cartResponse struct {
	Items []order.Item `json:"items"`
}

// @Summary Получить корзину в формате запроса на создание заказа
// @Security Bearer
// @Success 200 {object} cartResponse
// @Failure 401 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Failure 503 {object} errorResponse
// @Router /api/v1/cart [get]
func (g *gateway) getCart(w http.ResponseWriter, r *http.Request, user string) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	cart, err := g.cart.GetCart(ctx, &pb.CartRequest{UserId: user})
	writeCart(w, cart, err)
}

type quantityInput struct {
	Quantity *int32 `json:"quantity" binding:"required" minimum:"0" example:"2"`
}

// @Summary Установить количество товара в корзине
// @Description Нулевое количество удаляет позицию. Цена и название берутся из каталога.
// @Security Bearer
// @Accept json
// @Param id path int true "ID товара" minimum(1)
// @Param input body quantityInput true "Количество"
// @Success 200 {object} cartResponse
// @Failure 400 {object} errorResponse
// @Failure 401 {object} errorResponse
// @Failure 404 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Failure 503 {object} errorResponse
// @Router /api/v1/cart/items/{id} [put]
func (g *gateway) setItem(w http.ResponseWriter, r *http.Request, user string) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errorResponse{"invalid product id", "INVALID_ID"})
		return
	}
	var input quantityInput
	if !readJSON(w, r, &input) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	cart, err := g.cart.SetItem(ctx, &pb.SetItemRequest{UserId: user, ProductId: id, Quantity: input.Quantity})
	writeCart(w, cart, err)
}
