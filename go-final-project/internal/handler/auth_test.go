package handler

import (
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestTokenRequiresExpirationInFuture(t *testing.T) {
	g := gateway{key: make([]byte, 32)}
	rand.Read(g.key)
	protected := g.authorized(func(http.ResponseWriter, *http.Request, string) {
		t.Fatal("unexpected access")
	})
	for _, expiration := range []*jwt.NumericDate{nil, jwt.NewNumericDate(time.Now().Add(-time.Minute))} {
		claims := jwt.RegisteredClaims{Subject: "demo", ExpiresAt: expiration}
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(g.key)
		require.NoError(t, err)
		r := httptest.NewRequest("GET", "/api/v1/cart", nil)
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		protected(w, r)
		require.Equal(t, http.StatusUnauthorized, w.Code)
	}
}
