package handler_test

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

const orders = "/api/v1/orders"

func request(t *testing.T, router http.Handler, method, path, body string, code int) string {
	t.Helper()
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	require.Equal(t, code, w.Code, w.Body.String())
	require.Equal(t, "application/json", w.Header().Get("Content-Type"))
	return w.Body.String()
}

func TestOrdersAPI(t *testing.T) {
	router := handler.NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.Default())
	require.JSONEq(t, `{"status":"ok"}`, request(t, router, "GET", "/health", "", 200))
	require.JSONEq(t, "[]", request(t, router, "GET", orders, "", 200))
	body := `{"items":[{"name":"Keyboard","quantity":2,"price":150000}]}`
	created := request(t, router, "POST", orders, body, 201)
	require.Contains(t, created, `"total_price":300000`)
	require.Contains(t, created, `"status":"new"`)
	require.JSONEq(t, created, request(t, router, "GET", orders+"/1", "", 200))
	require.JSONEq(t, "["+created+"]", request(t, router, "GET", orders, "", 200))
	for _, status := range []string{"processing", "completed"} {
		updated := request(t, router, "PATCH", orders+"/1/status", `{"status":"`+status+`"}`, 200)
		require.JSONEq(t, strings.Replace(created, `"new"`, `"`+status+`"`, 1), updated)
	}
	history := request(t, router, "GET", orders+"/1/history", "", 200)
	var changes []order.StatusChange
	require.NoError(t, json.Unmarshal([]byte(history), &changes))
	require.Len(t, changes, 3)
	for i, status := range []order.Status{"new", "processing", "completed"} {
		require.Equal(t, status, changes[i].Status)
		require.NotZero(t, changes[i].ChangedAt)
	}
	conflict := request(t, router, "PATCH", orders+"/1/status", `{"status":"cancelled"}`, 409)
	require.JSONEq(t, `{"error":"status transition is not allowed","code":"INVALID_STATUS_TRANSITION"}`, conflict)
	require.JSONEq(t, history, request(t, router, "GET", orders+"/1/history", "", 200))
}

func TestErrors(t *testing.T) {
	router := handler.NewRouter(service.NewOrderService(memory.NewOrderRepository()), slog.Default())
	for _, tc := range []struct {
		method, path, body string
		status             int
		code               string
	}{
		{"POST", "", "{", 400, "INVALID_JSON"},
		{"POST", "", "{} {}", 400, "INVALID_JSON"},
		{"POST", "", `{"items":[]}`, 400, "INVALID_ORDER"},
		{"GET", "/bad", "", 400, "INVALID_ID"},
		{"GET", "/1", "", 404, "ORDER_NOT_FOUND"},
		{"GET", "/1/history", "", 404, "ORDER_NOT_FOUND"},
		{"PATCH", "/1/status", `{"status":"bad"}`, 400, "INVALID_STATUS"},
	} {
		got := request(t, router, tc.method, orders+tc.path, tc.body, tc.status)
		require.Contains(t, got, `"code":"`+tc.code+`"`)
	}
}

func TestRecovery(t *testing.T) {
	router := handler.NewRouter(nil, slog.Default())
	require.JSONEq(t, `{"code":"INTERNAL_ERROR","error":"internal server error"}`, request(t, router, "GET", orders, "", 500))
}
