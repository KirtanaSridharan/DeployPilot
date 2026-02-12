package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/kirtanasridharan/deploypilot/internal/model"
	"github.com/kirtanasridharan/deploypilot/internal/service"
)

// DeployHandler handles service and deployment HTTP requests.
type DeployHandler struct {
	deployService *service.DeployService
}

// NewDeployHandler creates a new DeployHandler.
func NewDeployHandler(deployService *service.DeployService) *DeployHandler {
	return &DeployHandler{deployService: deployService}
}

// ── Service Endpoints ───────────────────────────────────────────────

// createServiceRequest is the JSON body for POST /services.
type createServiceRequest struct {
	Name        string `json:"name"`
	RepoURL     string `json:"repo_url"`
	Environment string `json:"environment"`
}

// ListServices handles GET /services — all roles can access.
func (h *DeployHandler) ListServices(w http.ResponseWriter, r *http.Request) {
	services, err := h.deployService.ListServices(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list services")
		return
	}
	// Return empty array instead of null when no services exist
	if services == nil {
		services = []model.Service{}
	}
	writeJSON(w, http.StatusOK, services)
}

// CreateService handles POST /services — admin only.
func (h *DeployHandler) CreateService(w http.ResponseWriter, r *http.Request) {
	var req createServiceRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "Invalid request body")
		return
	}

	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "Service name is required")
		return
	}

	svc, err := h.deployService.CreateService(r.Context(), req.Name, req.RepoURL, req.Environment)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to create service")
		return
	}

	writeJSON(w, http.StatusCreated, svc)
}

// GetService handles GET /services/{id} — all roles can access.
func (h *DeployHandler) GetService(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid service ID")
		return
	}

	svc, err := h.deployService.GetService(r.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrServiceNotFound) {
			writeError(w, http.StatusNotFound, "Service not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "Failed to get service")
		return
	}

	writeJSON(w, http.StatusOK, svc)
}

// DeleteService handles DELETE /services/{id} — admin only.
func (h *DeployHandler) DeleteService(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid service ID")
		return
	}

	if err := h.deployService.DeleteService(r.Context(), id); err != nil {
		if errors.Is(err, service.ErrServiceNotFound) {
			writeError(w, http.StatusNotFound, "Service not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "Failed to delete service")
		return
	}

	writeJSON(w, http.StatusOK, map[string]string{"message": "Service deleted"})
}

// ── Deployment Endpoints ────────────────────────────────────────────

// triggerDeployRequest is the JSON body for POST /services/{id}/deploy.
type triggerDeployRequest struct {
	Version string `json:"version"`
}

// TriggerDeploy handles POST /services/{id}/deploy — admin and developer.
func (h *DeployHandler) TriggerDeploy(w http.ResponseWriter, r *http.Request) {
	serviceID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid service ID")
		return
	}

	var req triggerDeployRequest
	json.NewDecoder(r.Body).Decode(&req) // version is optional

	// Get the user ID from the JWT claims
	claims := GetClaimsFromContext(r.Context())
	if claims == nil {
		writeError(w, http.StatusUnauthorized, "Not authenticated")
		return
	}

	dep, err := h.deployService.TriggerDeploy(r.Context(), serviceID, claims.UserID, req.Version)
	if err != nil {
		if errors.Is(err, service.ErrServiceNotFound) {
			writeError(w, http.StatusNotFound, "Service not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "Failed to trigger deploy")
		return
	}

	writeJSON(w, http.StatusCreated, dep)
}

// ListDeployments handles GET /services/{id}/deployments — all roles.
func (h *DeployHandler) ListDeployments(w http.ResponseWriter, r *http.Request) {
	serviceID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid service ID")
		return
	}

	deployments, err := h.deployService.ListDeployments(r.Context(), serviceID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to list deployments")
		return
	}
	if deployments == nil {
		deployments = []model.Deployment{}
	}
	writeJSON(w, http.StatusOK, deployments)
}

// GetDeployLogs handles GET /deployments/{id}/logs — all roles.
func (h *DeployHandler) GetDeployLogs(w http.ResponseWriter, r *http.Request) {
	deployID, err := strconv.Atoi(chi.URLParam(r, "id"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "Invalid deployment ID")
		return
	}

	logs, err := h.deployService.GetDeployLogs(r.Context(), deployID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Failed to get logs")
		return
	}
	if logs == nil {
		logs = []model.DeployLog{}
	}
	writeJSON(w, http.StatusOK, logs)
}
