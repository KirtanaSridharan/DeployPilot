package cache

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/redis/go-redis/v9"
)

// DashboardStats holds the aggregated stats shown on the dashboard.
type DashboardStats struct {
	TotalServices    int              `json:"total_services"`
	TotalDeployments int              `json:"total_deployments"`
	SuccessCount     int              `json:"success_count"`
	FailedCount      int              `json:"failed_count"`
	SuccessRate      float64          `json:"success_rate"` // 0.0 to 1.0
	RecentDeploys    []RecentDeploy   `json:"recent_deploys"`
}

// RecentDeploy is a simplified deployment for the dashboard view.
type RecentDeploy struct {
	ID          int        `json:"id"`
	ServiceName string     `json:"service_name"`
	Version     string     `json:"version"`
	Status      string     `json:"status"`
	StartedAt   time.Time  `json:"started_at"`
	FinishedAt  *time.Time `json:"finished_at"`
}

// Cache wraps Redis and provides caching methods.
type Cache struct {
	redis *redis.Client
	db    *sql.DB
}

// New creates a new Cache.
func New(rdb *redis.Client, db *sql.DB) *Cache {
	return &Cache{redis: rdb, db: db}
}

// ── Dashboard Stats ─────────────────────────────────────────────────

const dashboardStatsKey = "dashboard:stats"
const dashboardStatsTTL = 60 * time.Second

// GetDashboardStats implements the cache-aside pattern:
// 1. Try Redis first (fast path)
// 2. On cache miss, query PostgreSQL (slow path)
// 3. Store the result in Redis for next time
func (c *Cache) GetDashboardStats(ctx context.Context) (*DashboardStats, error) {
	// ── Step 1: Try cache (fast path) ───────────────────────────────
	cached, err := c.redis.Get(ctx, dashboardStatsKey).Result()
	if err == nil {
		// Cache HIT — deserialize and return
		var stats DashboardStats
		if err := json.Unmarshal([]byte(cached), &stats); err == nil {
			return &stats, nil
		}
		// If unmarshal fails, fall through to recompute
	}
	// err != nil means cache MISS (key doesn't exist) — that's normal, not an error

	// ── Step 2: Compute from database (slow path) ──────────────────
	stats, err := c.computeStats(ctx)
	if err != nil {
		return nil, err
	}

	// ── Step 3: Store in cache for next time ────────────────────────
	data, err := json.Marshal(stats)
	if err == nil {
		// Best-effort caching — if Redis is down, we still return the data
		c.redis.Set(ctx, dashboardStatsKey, data, dashboardStatsTTL)
	}

	return stats, nil
}

// InvalidateDashboardStats deletes the cached stats.
// Call this when data changes (deploy finishes, service created/deleted).
func (c *Cache) InvalidateDashboardStats(ctx context.Context) {
	c.redis.Del(ctx, dashboardStatsKey)
}

// computeStats runs the actual SQL queries to calculate dashboard stats.
// This is the "expensive" operation we're caching.
func (c *Cache) computeStats(ctx context.Context) (*DashboardStats, error) {
	stats := &DashboardStats{}

	// Count total services
	err := c.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM services`,
	).Scan(&stats.TotalServices)
	if err != nil {
		return nil, err
	}

	// Count total deployments and breakdowns
	err = c.db.QueryRowContext(ctx,
		`SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status = 'success'),
			COUNT(*) FILTER (WHERE status = 'failed')
		 FROM deployments`,
	).Scan(&stats.TotalDeployments, &stats.SuccessCount, &stats.FailedCount)
	if err != nil {
		return nil, err
	}

	// Calculate success rate (avoid division by zero)
	if stats.TotalDeployments > 0 {
		stats.SuccessRate = float64(stats.SuccessCount) / float64(stats.TotalDeployments)
	}

	// Get 5 most recent deployments with service names
	rows, err := c.db.QueryContext(ctx,
		`SELECT d.id, s.name, d.version, d.status, d.started_at, d.finished_at
		 FROM deployments d
		 JOIN services s ON d.service_id = s.id
		 ORDER BY d.started_at DESC
		 LIMIT 5`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var rd RecentDeploy
		if err := rows.Scan(&rd.ID, &rd.ServiceName, &rd.Version, &rd.Status, &rd.StartedAt, &rd.FinishedAt); err != nil {
			return nil, err
		}
		stats.RecentDeploys = append(stats.RecentDeploys, rd)
	}
	if stats.RecentDeploys == nil {
		stats.RecentDeploys = []RecentDeploy{}
	}

	return stats, rows.Err()
}
