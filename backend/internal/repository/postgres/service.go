package postgres

import (
	"context"
	"database/sql"

	"github.com/kirtanasridharan/deploypilot/internal/model"
)

// ServiceRepo handles all service-related database operations.
type ServiceRepo struct {
	db *sql.DB
}

// NewServiceRepo creates a new ServiceRepo.
func NewServiceRepo(db *sql.DB) *ServiceRepo {
	return &ServiceRepo{db: db}
}

// Create inserts a new service.
func (r *ServiceRepo) Create(ctx context.Context, name, repoURL, environment string) (*model.Service, error) {
	svc := &model.Service{}
	err := r.db.QueryRowContext(ctx,
		`INSERT INTO services (name, repo_url, environment)
		 VALUES ($1, $2, $3)
		 RETURNING id, name, repo_url, environment, status, created_at, updated_at`,
		name, repoURL, environment,
	).Scan(&svc.ID, &svc.Name, &svc.RepoURL, &svc.Environment, &svc.Status, &svc.CreatedAt, &svc.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return svc, nil
}

// GetByID finds a service by ID.
func (r *ServiceRepo) GetByID(ctx context.Context, id int) (*model.Service, error) {
	svc := &model.Service{}
	err := r.db.QueryRowContext(ctx,
		`SELECT id, name, repo_url, environment, status, created_at, updated_at
		 FROM services WHERE id = $1`,
		id,
	).Scan(&svc.ID, &svc.Name, &svc.RepoURL, &svc.Environment, &svc.Status, &svc.CreatedAt, &svc.UpdatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return svc, nil
}

// List returns all services ordered by most recently created.
func (r *ServiceRepo) List(ctx context.Context) ([]model.Service, error) {
	rows, err := r.db.QueryContext(ctx,
		`SELECT id, name, repo_url, environment, status, created_at, updated_at
		 FROM services ORDER BY created_at DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var services []model.Service
	for rows.Next() {
		var svc model.Service
		if err := rows.Scan(&svc.ID, &svc.Name, &svc.RepoURL, &svc.Environment, &svc.Status, &svc.CreatedAt, &svc.UpdatedAt); err != nil {
			return nil, err
		}
		services = append(services, svc)
	}
	return services, rows.Err()
}

// UpdateStatus updates a service's status (e.g., active → deploying).
func (r *ServiceRepo) UpdateStatus(ctx context.Context, id int, status string) error {
	_, err := r.db.ExecContext(ctx,
		`UPDATE services SET status = $1, updated_at = NOW() WHERE id = $2`,
		status, id,
	)
	return err
}

// Delete removes a service by ID. CASCADE will also delete its deployments.
func (r *ServiceRepo) Delete(ctx context.Context, id int) error {
	_, err := r.db.ExecContext(ctx,
		`DELETE FROM services WHERE id = $1`,
		id,
	)
	return err
}
