package handler

import (
	"context"

	"github.com/kirtanasridharan/deploypilot/internal/service"
)

// contextKey is a private type for context keys to avoid collisions.
type contextKey string

const claimsKey contextKey = "claims"

// SetClaimsInContext stores JWT claims in the request context.
func SetClaimsInContext(ctx context.Context, claims *service.Claims) context.Context {
	return context.WithValue(ctx, claimsKey, claims)
}

// GetClaimsFromContext retrieves JWT claims from the request context.
func GetClaimsFromContext(ctx context.Context) *service.Claims {
	claims, ok := ctx.Value(claimsKey).(*service.Claims)
	if !ok {
		return nil
	}
	return claims
}
