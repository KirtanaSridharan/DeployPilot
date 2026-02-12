package model

import "time"

// Deployment represents a single deploy attempt of a service.
// Each time someone clicks "Deploy", one of these is created.
type Deployment struct {
	ID          int        `json:"id"`
	ServiceID   int        `json:"service_id"`
	TriggeredBy int        `json:"triggered_by"` // user ID who triggered the deploy
	Status      string     `json:"status"`       // pending, running, success, failed
	Version     string     `json:"version"`      // e.g. "v1.2.3" or a git SHA
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`  // nil while still running
}
