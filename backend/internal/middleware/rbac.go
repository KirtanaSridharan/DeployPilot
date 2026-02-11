package middleware

import (
	"net/http"

	"github.com/kirtanasridharan/deploypilot/internal/handler"
)

// RequireRole returns middleware that checks if the authenticated user
// has one of the allowed roles. Must be used AFTER Auth middleware.
//
// Usage:
//
//	r.With(RequireRole("admin")).Post("/services", handler.CreateService)
//	r.With(RequireRole("admin", "developer")).Post("/deploy", handler.Deploy)
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := handler.GetClaimsFromContext(r.Context())
			if claims == nil {
				http.Error(w, `{"error":"Not authenticated"}`, http.StatusUnauthorized)
				return
			}

			// Check if the user's role is in the allowed list
			for _, role := range allowedRoles {
				if claims.Role == role {
					next.ServeHTTP(w, r)
					return
				}
			}

			// Role not found in allowed list
			http.Error(w, `{"error":"Insufficient permissions"}`, http.StatusForbidden)
		})
	}
}
