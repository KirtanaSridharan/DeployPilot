package handler_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/lib/pq"
	"github.com/redis/go-redis/v9"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/kirtanasridharan/deploypilot/internal/cache"
	"github.com/kirtanasridharan/deploypilot/internal/handler"
	"github.com/kirtanasridharan/deploypilot/internal/middleware"
	mongorepo "github.com/kirtanasridharan/deploypilot/internal/repository/mongo"
	"github.com/kirtanasridharan/deploypilot/internal/repository/postgres"
	"github.com/kirtanasridharan/deploypilot/internal/service"
)

// deployTestSetup creates all dependencies including MongoDB and returns
// a router with auth + deploy routes, plus helper to get tokens.
func deployTestSetup(t *testing.T) (*chi.Mux, *service.AuthService) {
	t.Helper()

	// Reuse the auth test setup to get Redis connection for auth
	_, authService := testSetup(t)

	// Connect to MongoDB
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	mongoClient, err := mongo.Connect(ctx, options.Client().ApplyURI("mongodb://deploypilot:deploypilot@localhost:27017/?authSource=admin"))
	if err != nil {
		t.Skipf("MongoDB not available, skipping: %v", err)
	}
	if err := mongoClient.Ping(ctx, nil); err != nil {
		t.Skipf("MongoDB not available, skipping: %v", err)
	}
	t.Cleanup(func() { mongoClient.Disconnect(context.Background()) })

	mongoDB := mongoClient.Database("deploypilot_test")
	// Clean up test logs
	mongoDB.Collection("deploy_logs").Drop(ctx)

	// We need the same db connection for deploy repos — extract it from testSetup
	// Since testSetup already created the router, we need to recreate with deploy routes
	db := getTestDB(t)

	// Clean services too (testSetup only cleans deployments + users)
	db.ExecContext(ctx, "DELETE FROM deployments")
	db.ExecContext(ctx, "DELETE FROM services")
	db.ExecContext(ctx, "DELETE FROM users")

	// Connect to Redis for cache
	rdb := redis.NewClient(&redis.Options{Addr: "localhost:6379"})
	if err := rdb.Ping(ctx).Err(); err != nil {
		t.Skipf("Redis not available, skipping: %v", err)
	}
	t.Cleanup(func() { rdb.Close() })
	// Clean Redis test keys
	rdb.FlushDB(ctx)

	appCache := cache.New(rdb, db)

	serviceRepo := postgres.NewServiceRepo(db)
	deploymentRepo := postgres.NewDeploymentRepo(db)
	logRepo := mongorepo.NewDeployLogRepo(mongoDB)
	deployService := service.NewDeployService(serviceRepo, deploymentRepo, logRepo, appCache)
	deployHandler := handler.NewDeployHandler(deployService)
	dashboardHandler := handler.NewDashboardHandler(appCache)

	// Build a fresh router with all routes
	r := chi.NewRouter()

	// Auth routes (public)
	authHandler := handler.NewAuthHandler(authService)
	r.Post("/api/auth/register", authHandler.Register)
	r.Post("/api/auth/login", authHandler.Login)

	// Protected routes
	r.Group(func(r chi.Router) {
		r.Use(middleware.Auth(authService))

		r.Get("/api/auth/me", authHandler.Me)

		r.Get("/api/services", deployHandler.ListServices)
		r.Get("/api/services/{id}", deployHandler.GetService)
		r.With(middleware.RequireRole("admin")).Post("/api/services", deployHandler.CreateService)
		r.With(middleware.RequireRole("admin")).Delete("/api/services/{id}", deployHandler.DeleteService)

		r.With(middleware.RequireRole("admin", "developer")).Post("/api/services/{id}/deploy", deployHandler.TriggerDeploy)
		r.Get("/api/services/{id}/deployments", deployHandler.ListDeployments)
		r.Get("/api/deployments/{id}/logs", deployHandler.GetDeployLogs)

		r.Get("/api/dashboard/stats", dashboardHandler.GetStats)
	})

	return r, authService
}

// getTestDB returns a database connection for tests.
func getTestDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("postgres", "host=localhost port=5432 user=deploypilot password=deploypilot dbname=deploypilot sslmode=disable")
	if err != nil {
		t.Fatalf("Failed to connect to PostgreSQL: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// registerAndGetToken is a helper that creates a user and returns their access token.
func registerAndGetToken(t *testing.T, router http.Handler, email, password string) string {
	t.Helper()
	w := postJSON(router, "/api/auth/register", map[string]string{
		"email": email, "password": password,
	})
	if w.Code != http.StatusCreated {
		t.Fatalf("Failed to register user %s: %d %s", email, w.Code, w.Body.String())
	}
	var resp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&resp)
	return resp["tokens"].(map[string]interface{})["access_token"].(string)
}

// setUserRole directly updates a user's role in the database (for test setup).
func setUserRole(t *testing.T, email, role string) {
	t.Helper()
	db := getTestDB(t)
	_, err := db.ExecContext(context.Background(),
		"UPDATE users SET role = $1 WHERE email = $2", role, email)
	if err != nil {
		t.Fatalf("Failed to set role: %v", err)
	}
}

// ── Service CRUD Tests ──────────────────────────────────────────────

func TestCreateService_AdminOnly(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Register as admin
	token := registerAndGetToken(t, router, "admin@test.com", "password123")
	setUserRole(t, "admin@test.com", "admin")
	// Re-login to get token with updated role
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "admin@test.com", "password": "password123",
	})
	var loginResp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&loginResp)
	token = loginResp["tokens"].(map[string]interface{})["access_token"].(string)

	// Admin can create a service
	w = postJSONWithToken(router, "/api/services", map[string]string{
		"name": "payment-service", "repo_url": "https://github.com/example/pay", "environment": "staging",
	}, token)

	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var svc map[string]interface{}
	json.NewDecoder(w.Body).Decode(&svc)
	if svc["name"] != "payment-service" {
		t.Errorf("Expected name payment-service, got %v", svc["name"])
	}
	if svc["status"] != "inactive" {
		t.Errorf("Expected default status inactive, got %v", svc["status"])
	}
}

func TestCreateService_ViewerForbidden(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Register as viewer (default role)
	token := registerAndGetToken(t, router, "viewer@test.com", "password123")

	w := postJSONWithToken(router, "/api/services", map[string]string{
		"name": "should-fail",
	}, token)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 Forbidden for viewer, got %d: %s", w.Code, w.Body.String())
	}
}

func TestListServices_AllRoles(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Viewer can list services
	token := registerAndGetToken(t, router, "viewer@test.com", "password123")

	w := getWithToken(router, "/api/services", token)

	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var services []interface{}
	json.NewDecoder(w.Body).Decode(&services)
	if len(services) != 0 {
		t.Errorf("Expected empty list, got %d services", len(services))
	}
}

func TestDeleteService_AdminOnly(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Create service as admin
	registerAndGetToken(t, router, "admin@test.com", "password123")
	setUserRole(t, "admin@test.com", "admin")
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "admin@test.com", "password": "password123",
	})
	var loginResp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&loginResp)
	adminToken := loginResp["tokens"].(map[string]interface{})["access_token"].(string)

	w = postJSONWithToken(router, "/api/services", map[string]string{
		"name": "to-delete",
	}, adminToken)
	var svc map[string]interface{}
	json.NewDecoder(w.Body).Decode(&svc)
	svcID := int(svc["id"].(float64))

	// Admin can delete
	w = deleteWithToken(router, fmt.Sprintf("/api/services/%d", svcID), adminToken)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
	}

	// Verify it's gone
	w = getWithToken(router, fmt.Sprintf("/api/services/%d", svcID), adminToken)
	if w.Code != http.StatusNotFound {
		t.Errorf("Expected 404 after delete, got %d", w.Code)
	}
}

// ── Deployment Tests ────────────────────────────────────────────────

func TestTriggerDeploy_Success(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Create admin + service
	token := registerAndGetToken(t, router, "dev@test.com", "password123")
	setUserRole(t, "dev@test.com", "admin")
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "dev@test.com", "password": "password123",
	})
	var loginResp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&loginResp)
	token = loginResp["tokens"].(map[string]interface{})["access_token"].(string)

	// Create a service
	w = postJSONWithToken(router, "/api/services", map[string]string{
		"name": "deploy-test-svc",
	}, token)
	var svc map[string]interface{}
	json.NewDecoder(w.Body).Decode(&svc)
	svcID := int(svc["id"].(float64))

	// Trigger deploy
	w = postJSONWithToken(router, fmt.Sprintf("/api/services/%d/deploy", svcID), map[string]string{
		"version": "v1.0.0",
	}, token)

	if w.Code != http.StatusCreated {
		t.Fatalf("Expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var dep map[string]interface{}
	json.NewDecoder(w.Body).Decode(&dep)
	if dep["status"] != "pending" {
		t.Errorf("Expected status pending, got %v", dep["status"])
	}
	if dep["version"] != "v1.0.0" {
		t.Errorf("Expected version v1.0.0, got %v", dep["version"])
	}
}

func TestTriggerDeploy_ViewerForbidden(t *testing.T) {
	router, _ := deployTestSetup(t)

	token := registerAndGetToken(t, router, "viewer@test.com", "password123")

	w := postJSONWithToken(router, "/api/services/1/deploy", map[string]string{
		"version": "v1.0.0",
	}, token)

	if w.Code != http.StatusForbidden {
		t.Errorf("Expected 403 for viewer, got %d: %s", w.Code, w.Body.String())
	}
}

func TestDeployLogs_AfterDeploy(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Create admin + service + trigger deploy
	registerAndGetToken(t, router, "admin@test.com", "password123")
	setUserRole(t, "admin@test.com", "admin")
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "admin@test.com", "password": "password123",
	})
	var loginResp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&loginResp)
	token := loginResp["tokens"].(map[string]interface{})["access_token"].(string)

	w = postJSONWithToken(router, "/api/services", map[string]string{
		"name": "log-test-svc",
	}, token)
	var svc map[string]interface{}
	json.NewDecoder(w.Body).Decode(&svc)
	svcID := int(svc["id"].(float64))

	// Trigger deploy
	w = postJSONWithToken(router, fmt.Sprintf("/api/services/%d/deploy", svcID), map[string]string{}, token)
	var dep map[string]interface{}
	json.NewDecoder(w.Body).Decode(&dep)
	depID := int(dep["id"].(float64))

	// Wait for simulation to complete (5 steps × 1 second + buffer)
	time.Sleep(8 * time.Second)

	// Check logs exist
	w = getWithToken(router, fmt.Sprintf("/api/deployments/%d/logs", depID), token)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var logs []interface{}
	json.NewDecoder(w.Body).Decode(&logs)
	if len(logs) < 5 {
		t.Errorf("Expected at least 5 log lines, got %d", len(logs))
	}

	// Check deployment finished (success or failed — both are valid)
	w = getWithToken(router, fmt.Sprintf("/api/services/%d/deployments", svcID), token)
	var deployments []map[string]interface{}
	json.NewDecoder(w.Body).Decode(&deployments)
	if len(deployments) == 0 {
		t.Fatal("Expected at least one deployment")
	}
	status := deployments[0]["status"].(string)
	if status != "success" && status != "failed" {
		t.Errorf("Expected status success or failed, got %s", status)
	}
}

// ── Dashboard Stats Tests ─────────────────────────────────────────

func TestDashboardStats_EmptyState(t *testing.T) {
	router, _ := deployTestSetup(t)

	token := registerAndGetToken(t, router, "viewer@test.com", "password123")

	w := getWithToken(router, "/api/dashboard/stats", token)
	if w.Code != http.StatusOK {
		t.Fatalf("Expected 200, got %d: %s", w.Code, w.Body.String())
	}

	var stats map[string]interface{}
	json.NewDecoder(w.Body).Decode(&stats)

	// Empty database should return zeros
	if stats["total_services"].(float64) != 0 {
		t.Errorf("Expected 0 services, got %v", stats["total_services"])
	}
	if stats["total_deployments"].(float64) != 0 {
		t.Errorf("Expected 0 deployments, got %v", stats["total_deployments"])
	}
	if stats["success_rate"].(float64) != 0 {
		t.Errorf("Expected 0 success_rate, got %v", stats["success_rate"])
	}
	// recent_deploys should be an empty array, not null
	deploys := stats["recent_deploys"].([]interface{})
	if len(deploys) != 0 {
		t.Errorf("Expected empty recent_deploys, got %d", len(deploys))
	}
}

func TestDashboardStats_AfterServiceCreated(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Register admin
	registerAndGetToken(t, router, "admin@test.com", "password123")
	setUserRole(t, "admin@test.com", "admin")
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "admin@test.com", "password": "password123",
	})
	var loginResp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&loginResp)
	token := loginResp["tokens"].(map[string]interface{})["access_token"].(string)

	// Create a service
	postJSONWithToken(router, "/api/services", map[string]string{
		"name": "stats-test-svc",
	}, token)

	// Check stats reflect the new service
	w = getWithToken(router, "/api/dashboard/stats", token)
	var stats map[string]interface{}
	json.NewDecoder(w.Body).Decode(&stats)

	if stats["total_services"].(float64) != 1 {
		t.Errorf("Expected 1 service, got %v", stats["total_services"])
	}
}

func TestDashboardStats_AfterDeploy(t *testing.T) {
	router, _ := deployTestSetup(t)

	// Register admin + create service + trigger deploy
	registerAndGetToken(t, router, "admin@test.com", "password123")
	setUserRole(t, "admin@test.com", "admin")
	w := postJSON(router, "/api/auth/login", map[string]string{
		"email": "admin@test.com", "password": "password123",
	})
	var loginResp map[string]interface{}
	json.NewDecoder(w.Body).Decode(&loginResp)
	token := loginResp["tokens"].(map[string]interface{})["access_token"].(string)

	w = postJSONWithToken(router, "/api/services", map[string]string{
		"name": "stats-deploy-svc",
	}, token)
	var svc map[string]interface{}
	json.NewDecoder(w.Body).Decode(&svc)
	svcID := int(svc["id"].(float64))

	// Trigger deploy
	postJSONWithToken(router, fmt.Sprintf("/api/services/%d/deploy", svcID), map[string]string{
		"version": "v1.0.0",
	}, token)

	// Wait for simulation to finish
	time.Sleep(8 * time.Second)

	// Stats should reflect the completed deploy
	w = getWithToken(router, "/api/dashboard/stats", token)
	var stats map[string]interface{}
	json.NewDecoder(w.Body).Decode(&stats)

	if stats["total_services"].(float64) != 1 {
		t.Errorf("Expected 1 service, got %v", stats["total_services"])
	}
	if stats["total_deployments"].(float64) != 1 {
		t.Errorf("Expected 1 deployment, got %v", stats["total_deployments"])
	}

	// Either success or failed — both are valid
	successCount := stats["success_count"].(float64)
	failedCount := stats["failed_count"].(float64)
	if successCount+failedCount != 1 {
		t.Errorf("Expected 1 total (success+failed), got %v", successCount+failedCount)
	}

	// Recent deploys should have our deployment
	deploys := stats["recent_deploys"].([]interface{})
	if len(deploys) != 1 {
		t.Errorf("Expected 1 recent deploy, got %d", len(deploys))
	}
}

func TestDashboardStats_Unauthenticated(t *testing.T) {
	router, _ := deployTestSetup(t)

	// No token — should fail
	req := httptest.NewRequest("GET", "/api/dashboard/stats", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("Expected 401 for unauthenticated, got %d", w.Code)
	}
}

// ── Additional Test Helpers ─────────────────────────────────────────

// postJSONWithToken sends a POST with JSON body and Bearer token.
func postJSONWithToken(router http.Handler, path string, body interface{}, token string) *httptest.ResponseRecorder {
	jsonBytes, _ := json.Marshal(body)
	req := httptest.NewRequest("POST", path, bytes.NewReader(jsonBytes))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}

// deleteWithToken sends a DELETE request with a Bearer token.
func deleteWithToken(router http.Handler, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("DELETE", path, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	return w
}
