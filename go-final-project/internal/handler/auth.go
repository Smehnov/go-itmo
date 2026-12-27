package handler

import (
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type loginInput struct {
	Username string `json:"username" binding:"required" example:"demo"`
	Password string `json:"password" binding:"required"`
}

type loginResponse struct {
	Token string `json:"token"`
}

// @Summary Получить JWT для корзины на 30 минут
// @Accept json
// @Param input body loginInput true "Данные демо-пользователя"
// @Success 200 {object} loginResponse
// @Failure 400 {object} errorResponse
// @Failure 401 {object} errorResponse
// @Failure 500 {object} errorResponse
// @Router /api/v1/auth/login [post]
func (g *gateway) login(w http.ResponseWriter, r *http.Request) {
	var input loginInput
	if !readJSON(w, r, &input) {
		return
	}
	if input.Username != "demo" || subtle.ConstantTimeCompare([]byte(input.Password), []byte(g.password)) != 1 {
		writeJSON(w, 401, errorResponse{"invalid credentials", "UNAUTHORIZED"})
		return
	}
	claims := jwt.RegisteredClaims{
		Subject:   input.Username,
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(30 * time.Minute)),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(g.key)
	if err != nil {
		writeJSON(w, 500, internalError)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, loginResponse{Token: token})
}

func (g *gateway) authorized(next func(http.ResponseWriter, *http.Request, string)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		scheme, raw, _ := strings.Cut(r.Header.Get("Authorization"), " ")
		if strings.EqualFold(scheme, "Bearer") && raw != "" {
			var claims jwt.RegisteredClaims
			_, err := jwt.ParseWithClaims(raw, &claims, func(*jwt.Token) (any, error) { return g.key, nil },
				jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired())
			if err == nil && claims.Subject != "" {
				next(w, r, claims.Subject)
				return
			}
		}
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeJSON(w, 401, errorResponse{"valid bearer token required", "UNAUTHORIZED"})
	}
}
