package handler

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	_ "example.com/order-service/docs"
	"example.com/order-service/internal/order"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	httpSwagger "github.com/swaggo/http-swagger/v2"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service OrderService
	logger  *slog.Logger
}

func NewRouter(service OrderService, logger *slog.Logger) chi.Router {
	h := &Handler{service: service, logger: logger}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))
	router.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 404, errorResponse{"route not found", "NOT_FOUND"})
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, 405, errorResponse{"method not allowed", "METHOD_NOT_ALLOWED"})
	})
	router.Get("/swagger/*", httpSwagger.Handler())
	router.Get("/health", h.health)
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Post("/", h.create)
		r.Get("/", h.list)
		r.Get("/{id}", h.getByID)
		r.Patch("/{id}/status", h.updateStatus)
		r.Get("/{id}/history", h.history)
	})

	return router
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

var internalError = errorResponse{"internal server error", "INTERNAL_ERROR"}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, value any, err error) {
	switch {
	case err == nil:
		writeJSON(w, status, value)
	case errors.Is(err, order.ErrInvalidOrder):
		writeJSON(w, 400, errorResponse{order.ErrInvalidOrder.Error(), "INVALID_ORDER"})
	case errors.Is(err, order.ErrInvalidStatus):
		writeJSON(w, 400, errorResponse{order.ErrInvalidStatus.Error(), "INVALID_STATUS"})
	case errors.Is(err, order.ErrOrderNotFound):
		writeJSON(w, 404, errorResponse{order.ErrOrderNotFound.Error(), "ORDER_NOT_FOUND"})
	case errors.Is(err, order.ErrInvalidStatusTransition):
		writeJSON(w, 409, errorResponse{order.ErrInvalidStatusTransition.Error(), "INVALID_STATUS_TRANSITION"})
	default:
		requestID := middleware.GetReqID(r.Context())
		h.logger.Error("request failed", "error", err, "request_id", requestID)
		writeJSON(w, 500, internalError)
	}
}

func orderID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeJSON(w, 400, errorResponse{"invalid order id", "INVALID_ID"})
		return 0, false
	}
	return id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, target any) bool {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil || decoder.Decode(new(any)) != io.EOF {
		writeJSON(w, 400, errorResponse{"invalid JSON", "INVALID_JSON"})
		return false
	}
	return true
}

// @Summary Проверка доступности
// @Success 200 {object} map[string]string
// @Router /health [get]
func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok"})
}

// @Summary Создать заказ
// @Description Нужна хотя бы одна позиция с названием, положительным количеством и ценой.
// @Accept json
// @Param input body order.CreateOrderInput true "Данные запроса"
// @Success 201 {object} order.Order
// @Failure 400 {object} errorResponse "Некорректный запрос"
// @Failure 500 {object} errorResponse "Ошибка сервера"
// @Router /api/v1/orders [post]
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var input order.CreateOrderInput
	if !readJSON(w, r, &input) {
		return
	}
	value, err := h.service.Create(r.Context(), input)
	h.respond(w, r, 201, value, err)
}

// @Summary Получить все заказы
// @Success 200 {array} order.Order
// @Failure 500 {object} errorResponse "Ошибка сервера"
// @Router /api/v1/orders [get]
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	value, err := h.service.List(r.Context())
	h.respond(w, r, 200, value, err)
}

// @Summary Получить заказ
// @Param id path int true "ID заказа" minimum(1)
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse "Некорректный запрос"
// @Failure 404 {object} errorResponse "Заказ не найден"
// @Failure 500 {object} errorResponse "Ошибка сервера"
// @Router /api/v1/orders/{id} [get]
func (h *Handler) getByID(w http.ResponseWriter, r *http.Request) {
	id, ok := orderID(w, r)
	if !ok {
		return
	}
	value, err := h.service.GetByID(r.Context(), id)
	h.respond(w, r, 200, value, err)
}

// @Summary Изменить статус
// @Description Из new можно перейти в processing или cancelled, из processing в completed или cancelled.
// @Param id path int true "ID заказа" minimum(1)
// @Accept json
// @Param input body order.UpdateStatusInput true "Данные запроса"
// @Success 200 {object} order.Order
// @Failure 400 {object} errorResponse "Некорректный запрос"
// @Failure 404 {object} errorResponse "Заказ не найден"
// @Failure 409 {object} errorResponse "Переход запрещён"
// @Failure 500 {object} errorResponse "Ошибка сервера"
// @Router /api/v1/orders/{id}/status [patch]
func (h *Handler) updateStatus(w http.ResponseWriter, r *http.Request) {
	id, ok := orderID(w, r)
	if !ok {
		return
	}
	var input order.UpdateStatusInput
	if !readJSON(w, r, &input) {
		return
	}
	value, err := h.service.UpdateStatus(r.Context(), id, input.Status)
	h.respond(w, r, 200, value, err)
}

// @Summary Получить историю от первого статуса к последнему
// @Param id path int true "ID заказа" minimum(1)
// @Success 200 {array} order.StatusChange
// @Failure 400 {object} errorResponse "Некорректный запрос"
// @Failure 404 {object} errorResponse "Заказ не найден"
// @Failure 500 {object} errorResponse "Ошибка сервера"
// @Router /api/v1/orders/{id}/history [get]
func (h *Handler) history(w http.ResponseWriter, r *http.Request) {
	id, ok := orderID(w, r)
	if !ok {
		return
	}
	value, err := h.service.History(r.Context(), id)
	h.respond(w, r, 200, value, err)
}
