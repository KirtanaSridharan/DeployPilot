package handler_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"

	"github.com/kirtanasridharan/deploypilot/internal/handler"
	"github.com/kirtanasridharan/deploypilot/internal/middleware"
	"github.com/kirtanasridharan/deploypilot/internal/repository/postgres"
	"github.com/kirtanasridharan/deploypilot/internal/service"
)

// testSetup creates all the real dependencies (DB, Redis) and returns
// a configured router ready for testing.
func testSetup(t *testing.T) (*chi.Mux, *service.AuthService) {
	t.Helper()

	// Connect to the real test database (same as docker-compose)
	db, err := sql.Open("postgres", "host=localhost port=5432 user=deploypilot password=deploypilot dbname=deploypilot sslmode=disable")
	if err != nil {
		t.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	t.Cleanup(func() { db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Skipf("PostgreSQL not available, skipping: %v", err)
	}

	// Connect to Redis
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	t.Cleanup(func() { rdb.Close() })
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available, skipping: %v", err)
	}

	// Clean up test data before each test run
	db.ExecContext(ctx, "DELETE FROM deployments")
	db.ExecContext(ctx, "DELETE FROM users")

	// Wire up layers
	userRepo := postgres.NewUserRepo(db)
	authService := service.NewAuthService(userRepo, rdb, "test-secret")
	authHandler := handler.NewAuthHandler(authService)

	// Set up router
	r := chi.NewRouter()
	r.Post("/api/auth/register", authHandler.Register)
	r.Post("/api/auth/login", authHandler.Login)
	r.Post("/api/auth/refresh", authHandler.Refresh)
	r.Group(func(r chi.Router) {
		r.Use(middleware.Auth(authService))
		r.Get("/api/auth/me", authHandler.Me)
	})

	return r, authService
}

// postJSON is a helper that sends a POST request with a JSON body.
func postJSON(router http.Handler, path string, body interface{}) *httptest.ResponseRecorder {
	jsonBytes, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, bytes.NewReader(jsonBytes))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// getWithToken is a helper that sends a GET request with a Bearer token.
func getWithToken(router http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// ── Tests ───────────────────────────────────────────────────────────

func TestRegister_Success(t *testing.T) {
	router, _ := testSetup(t)

	w := postJSON(router, "/api/auth/register", map[string]string{
		"email":    "test@example.com",
		"password": "password123",
	})

	if w.Code != http.StatusCreated {
		t.Fatalf("Expected status 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)

	// Check user fields
	user := resp["user"].(map[string]interface{})
	if user["email"] != "test@example.com" {
		t.Errorf("Expected email test@example.com, got %v", user["email"])
	}
	if user["role"] != "viewer" {
		t.Errorf("Expected role viewer, got %v", user["role"])
	}
	// Password hash must NOT be in response
	if _, exists := user["password_hash"]; exists {
		t.Error("password_hash should not be in the response")
	}

	// Check tokens exist
	tokens := resp["tokens"].(map[string]interface{})
	if tokens["access_token"] == "" {
		t.Error("Expected access_token to be non-empty")
	}
	if tokens["refresh_token"] == "" {
		t.Error("Expected refresh_token to be non-empty")
	}
}

func TestRegister_DuplicateEmail(t *testing.T) {
	router, _ := testSetup(t)

	body := map[string]string{"email": "dupe@example.com", "password": "password123"}

	// First registration should succeed
	w := postJSON(router, "/api/auth/register", body)
	if w.Code != http.StatusCreated {
		t.Fatalf("First register failed: %d %s", w.Code, w.Body.String())
	}

	// Second registration with same email should fail
	w = postJSON(router, "/api/auth/register", body)
	if w.Code != http.StatusConflict {
		t.Errorf("Expected status 409 Conflict, got %d: %s", w.Code, w.Body.String())
	}
}

func TestRegister_Validation(t *testing.T) {
	router, _ := testSetup(t)

	tests := []struct {
		name string
		body map[string]string
		want int
	}{
		{"missing email", map[string]string{"password": "password123"}, http.StatusBadRequest},
		{"missing password", map[string]string{"email": "a@b.com"}, http.StatusBadRequest},
		{"short password", map[string]string{"email": "a@b.com", "password": "short"}, http.StatusBadRequest},
		{"empty body", map[string]string{}, http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := postJSON(router, "/api/auth/register", tt.body)
			if w.Code != tt.want {
				t.Errorf("Expected status %d, got %d: %s", tt.want, w.Code, w.Body.String())
			}
		})
	}
}

func TestLogin_Success(t *testing.T) {
	router, _ := testSetup(t)

	// Register first
	postJSON(router, "/api/auth/register", map[string]string{
		"email": "login@example.com", "password": "password123",
	})

	// Login
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "login@example.com", "password": "password123",
	})

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	user := resp["user"].(map[string]interface{})
	if user["email"] != "login@example.com" {
		t.Errorf("Expected email login@example.com, got %v", user["email"])
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	router, _ := testSetup(t)

	// Register
	postJSON(router, "/api/auth/register", map[string]string{
		"email": "wrong@example.com", "password": "password123",
	})

	// Login with wrong password
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "wrong@example.com", "password": "wrongpassword",
	})

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLogin_NonexistentUser(t *testing.T) {
	router, _ := testSetup(t)

	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "nobody@example.com", "password": "password123",
	})

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMe_WithValidToken(t *testing.T) {
	router, _ := testSetup(t)

	// Register and get token
	w := postJSON(router, "/api/auth/register", map[string]string{
		"email": "me@example.com", "password": "password123",
	})
	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	token := resp["tokens"].(map[string]interface{})["access_token"].(string)

	// Call /auth/me with the token
	w = getWithToken(router, "/api/auth/me", token)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var user map[string]interface{}
	json.NewDecoder(w.Body).Decode(&user)
	if user["email"] != "me@example.com" {
		t.Errorf("Expected email me@example.com, got %v", user["email"])
	}
}

func TestMe_WithoutToken(t *testing.T) {
	router, _ := testSetup(t)

	w := getWithToken(router, "/api/auth/me", "")

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestMe_WithInvalidToken(t *testing.T) {
	router, _ := testSetup(t)

	w := getWithToken(router, "/api/auth/me", "invalid.token.here")

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d: %s", w.Code, w.Body.String())
	}
}

func TestRefresh_Success(t *testing.T) {
	router, _ := testSetup(t)

	// Register and get refresh token
	w := postJSON(router, "/api/auth/register", map[string]string{
		"email": "refresh@example.com", "password": "password123",
	})
	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	refreshToken := resp["tokens"].(map[string]interface{})["refresh_token"].(string)

	// Use refresh token to get new tokens
	w = postJSON(router, "/api/auth/refresh", map[string]string{
		"refresh_token": refreshToken,
	})

	if w.Code != http.StatusOK {
		t.Fatalf("Expected status 200, got %d: %s", w.Code, w.Body.String())
	}

	var newTokens map[string]interface{}
	json.NewDecoder(w.Body).Decode(&newTokens)
	if newTokens["access_token"] == "" {
		t.Error("Expected new access_token")
	}
}

func TestRefresh_InvalidToken(t *testing.T) {
	router, _ := testSetup(t)

	w := postJSON(router, "/api/auth/refresh", map[string]string{
		"refresh_token": "invalid.refresh.token",
	})

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected status 401, got %d: %s", w.Code, w.Body.String())
	}
}
