package service

import (
	"context"
	"errors"
	"fmt"
	"log"
	"math/rand"
	"time"

	"github.com/kirtanasridharan/deploypilot/internal/cache"
	"github.com/kirtanasridharan/deploypilot/internal/model"
	mongorepo "github.com/kirtanasridharan/deploypilot/internal/repository/mongo"
	"github.com/kirtanasridharan/deploypilot/internal/repository/postgres"
)

var (
	ErrServiceNotFound    = errors.New("service not found")
	ErrDeploymentNotFound = errors.New("deployment not found")
)

// DeployService handles the business logic for services and deployments.
type DeployService struct {
	serviceRepo    *postgres.ServiceRepo
	deploymentRepo *postgres.DeploymentRepo
	logRepo        *mongorepo.DeployLogRepo
	cache          *cache.Cache
}

// NewDeployService creates a new DeployService.
func NewDeployService(
	serviceRepo *postgres.ServiceRepo,
	deploymentRepo *postgres.DeploymentRepo,
	logRepo *mongorepo.DeployLogRepo,
	cache *cache.Cache,
) *DeployService {
	return &DeployService{
		serviceRepo:    serviceRepo,
		deploymentRepo: deploymentRepo,
		logRepo:        logRepo,
		cache:          cache,
	}
}

// ── Service CRUD ────────────────────────────────────────────────────

// CreateService creates a new service.
func (s *DeployService) CreateService(ctx context.Context, name, repoURL, environment string) (*model.Service, error) {
	if name == "" {
		return nil, errors.New("service name is required")
	}
	if environment == "" {
		environment = "staging"
	}
	svc, err := s.serviceRepo.Create(ctx, name, repoURL, environment)
	if err != nil {
		return nil, err
	}
	// Service count changed → cached stats are stale
	s.cache.InvalidateDashboardStats(ctx)
	return svc, nil
}

// GetService returns a service by ID.
func (s *DeployService) GetService(ctx context.Context, id int) (*model.Service, error) {
	svc, err := s.serviceRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if svc == nil {
		return nil, ErrServiceNotFound
	}
	return svc, nil
}

// ListServices returns all services.
func (s *DeployService) ListServices(ctx context.Context) ([]model.Service, error) {
	return s.serviceRepo.List(ctx)
}

// DeleteService removes a service (cascades to deployments).
func (s *DeployService) DeleteService(ctx context.Context, id int) error {
	svc, err := s.serviceRepo.GetByID(ctx, id)
	if err != nil {
		return err
	}
	if svc == nil {
		return ErrServiceNotFound
	}
	if err := s.serviceRepo.Delete(ctx, id); err != nil {
		return err
	}
	// Service + its deployments removed → cached stats are stale
	s.cache.InvalidateDashboardStats(ctx)
	return nil
}

// ── Deployment Operations ───────────────────────────────────────────

// TriggerDeploy creates a deployment and starts the simulation in a goroutine.
func (s *DeployService) TriggerDeploy(ctx context.Context, serviceID, userID int, version string) (*model.Deployment, error) {
	// Verify the service exists
	svc, err := s.serviceRepo.GetByID(ctx, serviceID)
	if err != nil {
		return nil, err
	}
	if svc == nil {
		return nil, ErrServiceNotFound
	}

	if version == "" {
		version = fmt.Sprintf("v0.0.%d", time.Now().Unix()%1000)
	}

	// Create deployment record (status: "pending")
	dep, err := s.deploymentRepo.Create(ctx, serviceID, userID, version)
	if err != nil {
		return nil, fmt.Errorf("creating deployment: %w", err)
	}

	// Update service status to "deploying"
	s.serviceRepo.UpdateStatus(ctx, serviceID, "deploying")

	// Launch the simulation in a background goroutine
	go s.simulateDeploy(dep.ID, serviceID)

	return dep, nil
}

// GetDeployment returns a single deployment.
func (s *DeployService) GetDeployment(ctx context.Context, id int) (*model.Deployment, error) {
	dep, err := s.deploymentRepo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if dep == nil {
		return nil, ErrDeploymentNotFound
	}
	return dep, nil
}

// ListDeployments returns all deployments for a service.
func (s *DeployService) ListDeployments(ctx context.Context, serviceID int) ([]model.Deployment, error) {
	return s.deploymentRepo.ListByService(ctx, serviceID)
}

// GetDeployLogs returns all log lines for a deployment.
func (s *DeployService) GetDeployLogs(ctx context.Context, deploymentID int) ([]model.DeployLog, error) {
	return s.logRepo.GetByDeploymentID(ctx, deploymentID)
}

// ── Deploy Simulation ───────────────────────────────────────────────

// simulateDeploy runs in a background goroutine.
// It writes log lines to MongoDB every second, then randomly succeeds or fails.
func (s *DeployService) simulateDeploy(deploymentID, serviceID int) {
	// Use a fresh context since the HTTP request context is already done
	ctx := context.Background()

	// Mark as running
	s.deploymentRepo.SetRunning(ctx, deploymentID)
	s.writeLog(ctx, deploymentID, "info", "Deployment started")

	// Simulate steps
	steps := []string{
		"Pulling container image...",
		"Image pulled successfully",
		"Stopping old container...",
		"Starting new container...",
		"Running health check...",
	}

	for _, step := range steps {
		time.Sleep(1 * time.Second)
		s.writeLog(ctx, deploymentID, "info", step)
	}

	// 80% success, 20% failure
	if rand.Float64() < 0.8 {
		s.writeLog(ctx, deploymentID, "info", "Health check passed. Deployment successful!")
		s.deploymentRepo.UpdateStatus(ctx, deploymentID, "success")
		s.serviceRepo.UpdateStatus(ctx, serviceID, "active")
		log.Printf("Deployment %d: success", deploymentID)
	} else {
		s.writeLog(ctx, deploymentID, "error", "Health check failed: container exited with code 137 (OOMKilled)")
		s.writeLog(ctx, deploymentID, "error", "Deployment failed. Rolling back to previous version.")
		s.deploymentRepo.UpdateStatus(ctx, deploymentID, "failed")
		s.serviceRepo.UpdateStatus(ctx, serviceID, "failed")
		log.Printf("Deployment %d: failed", deploymentID)
	}

	// Deployment finished → stats changed (counts, success rate, recent deploys)
	s.cache.InvalidateDashboardStats(ctx)
}

// writeLog is a helper that inserts a log line and ignores errors (best-effort logging).
func (s *DeployService) writeLog(ctx context.Context, deploymentID int, level, line string) {
	if err := s.logRepo.Insert(ctx, deploymentID, line, level); err != nil {
		log.Printf("Failed to write deploy log: %v", err)
	}
}
