package model

import "time"

// DeployLog represents a single log line written during a deployment.
// Stored in MongoDB (not PostgreSQL) because logs are append-heavy,
// unstructured, and don't need relational joins.
type DeployLog struct {
	DeploymentID int       `json:"deployment_id" bson:"deployment_id"`
	Line         string    `json:"line"          bson:"line"`
	Level        string    `json:"level"         bson:"level"` // info, warn, error
	Timestamp    time.Time `json:"timestamp"     bson:"timestamp"`
}
