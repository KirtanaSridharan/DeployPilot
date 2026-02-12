package postgres

import (
	"context"
	"database/sql"

	"github.com/kirtanasridharan/deploypilot/internal/model"
)

// DeploymentRepo handles all deployment-related database operations.
type DeploymentRepo struct {
	db *sql.DB
}

// NewDeploymentRepo creates a new DeploymentRepo.
func NewDeploymentRepo(db *sql.DB) *DeploymentRepo {
	return &DeploymentRepo{db: db}
}

// Create inserts a new deployment record with status "pending".
func (r *DeploymentRepo) Create(ctx context.Context, serviceID, triggeredBy int, version string) (*model.Deployment, error) {
	dep := &model.Deployment{}
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO deployments (service_id, triggered_by, version)
		 VALUES ($1, $2, $3)
		 RETURNING id, service_id, triggered_by, status, version, started_at, finished_at`,
		serviceID, triggeredBy, version,
	).Scan(&dep.ID, &dep.ServiceID, &dep.TriggeredBy, &dep.Status, &dep.Version, &dep.StartedAt, &dep.FinishedAt)
	if err != nil {
		return nil, err
	}
	return dep, nil
}

// UpdateStatus sets a deployment's status and finished_at timestamp.
func (r *DeploymentRepo) UpdateStatus(ctx context.Context, id int, status string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE deployments SET status = $1, finished_at = NOW() WHERE id = $2`,
		status, id,
	)
	return err
}

// SetRunning marks a deployment as "running" (no finished_at yet).
func (r *DeploymentRepo) SetRunning(ctx context.Context, id int) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE deployments SET status = 'running' WHERE id = $1`,
		id,
	)
	return err
}

// GetByID finds a deployment by ID.
func (r *DeploymentRepo) GetByID(ctx context.Context, id int) (*model.Deployment, error) {
	dep := &model.Deployment{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, service_id, triggered_by, status, version, started_at, finished_at
		 FROM deployments WHERE id = $1`,
		id,
	).Scan(&dep.ID, &dep.ServiceID, &dep.TriggeredBy, &dep.Status, &dep.Version, &dep.StartedAt, &dep.FinishedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return dep, nil
}

// ListByService returns all deployments for a service, newest first.
func (r *DeploymentRepo) ListByService(ctx context.Context, serviceID int) ([]model.Deployment, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, service_id, triggered_by, status, version, started_at, finished_at
		 FROM deployments WHERE service_id = $1
		 ORDER BY started_at DESC`,
		serviceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var deployments []model.Deployment
	for rows.Next() {
		var dep model.Deployment
		if err := rows.Scan(&dep.ID, &dep.ServiceID, &dep.TriggeredBy, &dep.Status, &dep.Version, &dep.StartedAt, &dep.FinishedAt); err != nil {
			return nil, err
		}
		deployments = append(deployments, dep)
	}
	return deployments, rows.Err()
}
