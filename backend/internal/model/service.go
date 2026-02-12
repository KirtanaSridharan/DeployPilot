package model

import "time"

// Service represents an application that can be deployed.
// Think of it as one entry in your ArgoCD app list.
type Service struct {
	ID          int       `json:"id"`
	Name        string    `json:"name"`
	RepoURL     string    `json:"repo_url"`
	Environment string    `json:"environment"` // staging, production
	Status      string    `json:"status"`      // active, inactive, deploying, failed
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}
