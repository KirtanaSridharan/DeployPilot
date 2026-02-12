package handler

import (
	"net/http"

	"github.com/kirtanasridharan/deploypilot/internal/cache"
)

// DashboardHandler handles dashboard HTTP requests.
type DashboardHandler struct {
	cache *cache.Cache
}

// NewDashboardHandler creates a new DashboardHandler.
func NewDashboardHandler(c *cache.Cache) *DashboardHandler {
	return &DashboardHandler{cache: c}
}

// GetStats handles GET /dashboard/stats — all roles can access.
// Returns aggregated deployment and service statistics.
func (h *DashboardHandler) GetStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.cache.GetDashboardStats(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to get dashboard stats")
		return
	}
	writeJSON(w, http.StatusOK, stats)
}
