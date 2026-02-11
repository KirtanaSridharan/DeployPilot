package middleware

import (
	"net/http"
	"strings"

	"github.com/kirtanasridharan/deploypilot/internal/handler"
	"github.com/kirtanasridharan/deploypilot/internal/service"
)

// Auth returns middleware that validates JWT tokens on protected routes.
// It extracts the token from the Authorization header, validates it,
// and stores the claims in the request context for handlers to use.
func Auth(authService *service.AuthService) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			// Extract token from "Authorization: Bearer <token>" header
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" {
				http.Error(w, `{"error":"Missing authorization header"}`, http.StatusUnauthorized)
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || parts[0] != "Bearer" {
				http.Error(w, `{"error":"Invalid authorization format. Use: Bearer <token>"}`, http.StatusUnauthorized)
				return
			}
			tokenString := parts[1]

			// Validate the token and extract claims
			claims, err := authService.ValidateAccessToken(tokenString)
			if err != nil {
				http.Error(w, `{"error":"Invalid or expired token"}`, http.StatusUnauthorized)
				return
			}

			// Store claims in context so handlers can access the current user
			ctx := handler.SetClaimsInContext(r.Context(), claims)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
