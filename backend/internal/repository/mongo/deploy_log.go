package mongo

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/kirtanasridharan/deploypilot/internal/model"
)

// DeployLogRepo handles deploy log storage in MongoDB.
type DeployLogRepo struct {
	collection *mongo.Collection
}

// NewDeployLogRepo creates a new DeployLogRepo.
// It uses the "deploy_logs" collection in whatever MongoDB database is passed in.
func NewDeployLogRepo(db *mongo.Database) *DeployLogRepo {
	return &DeployLogRepo{
		collection: db.Collection("deploy_logs"),
	}
}

// Insert adds a single log line to MongoDB.
func (r *DeployLogRepo) Insert(ctx context.Context, deploymentID int, line, level string) error {
	_, err := r.collection.InsertOne(ctx, model.DeployLog{
		DeploymentID: deploymentID,
		Line:         line,
		Level:        level,
		Timestamp:    time.Now(),
	})
	return err
}

// GetByDeploymentID returns all log lines for a deployment, ordered by timestamp.
func (r *DeployLogRepo) GetByDeploymentID(ctx context.Context, deploymentID int) ([]model.DeployLog, error) {
	// Find all logs matching this deployment ID, sorted by time
	opts := options.Find().SetSort(bson.D{{Key: "timestamp", Value: 1}})
	cursor, err := r.collection.Find(ctx, bson.M{"deployment_id": deploymentID}, opts)
	if err != nil {
		return nil, err
	}
	defer cursor.Close(ctx)

	var logs []model.DeployLog
	if err := cursor.All(ctx, &logs); err != nil {
		return nil, err
	}
	return logs, nil
}
