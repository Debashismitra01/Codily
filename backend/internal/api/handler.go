package api

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"codily/internal/metrics"
	"codily/internal/model"
	"codily/internal/service"
	"codily/internal/storage"
	"codily/internal/tenant"
)

type Handler struct {
	svc        service.Servicer
	metricsH   http.HandlerFunc
	log        *slog.Logger
}

func NewHandler(
	svc service.Servicer,
	m *metrics.Counters,
	queueDepth func(context.Context) (int64, error),
	log *slog.Logger,
) *Handler {
	return &Handler{
		svc:      svc,
		metricsH: m.Handler(queueDepth),
		log:      log,
	}
}

func (h *Handler) SubmitJob(w http.ResponseWriter, r *http.Request) {
	var req model.SubmitRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	req.IdempotencyKey = strings.TrimSpace(r.Header.Get("Idempotency-Key"))

	resp, err := h.svc.Submit(r.Context(), &req)
	if err != nil {
		h.log.Warn("job submission failed", "err", err)
		if errors.Is(err, service.ErrForbidden) {
			respondError(w, http.StatusForbidden, err.Error())
			return
		}
		respondError(w, http.StatusBadRequest, err.Error())
		return
	}

	respondJSON(w, http.StatusCreated, resp)
}

func (h *Handler) GetJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseJobID(w, r)
	if !ok {
		return
	}

	job, err := h.svc.GetJob(r.Context(), id)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			respondError(w, http.StatusNotFound, "job not found")
			return
		}
		h.log.Error("get job error", "id", id, "err", err)
		respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	respondJSON(w, http.StatusOK, job)
}

func (h *Handler) ListJobs(w http.ResponseWriter, r *http.Request) {
	status := model.Status(r.URL.Query().Get("status"))
	jobType := strings.TrimSpace(r.URL.Query().Get("type"))
	tenantID := strings.TrimSpace(r.URL.Query().Get("tenant"))
	limit := parseLimit(r, 50)

	if status != "" {
		switch status {
		case model.StatusPending, model.StatusRunning, model.StatusSuccess,
			model.StatusFailed, model.StatusDeadLettered:
		default:
			respondError(w, http.StatusBadRequest, "invalid status; valid values: pending, running, success, failed, dead_lettered")
			return
		}
	}

	ctx := r.Context()
	if tenantID != "" {
		if info, ok := tenant.FromContext(ctx); ok {
			if info.Role == tenant.RoleOwner || info.Role == tenant.RoleAdmin {
				ctx = tenant.WithContext(ctx, tenant.Info{ID: tenantID, Role: info.Role})
			}
		}
	}
	jobs, err := h.svc.ListJobs(ctx, status, jobType, limit)
	if err != nil {
		h.log.Error("list jobs error", "err", err)
		respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	respondJSON(w, http.StatusOK, listResponse(jobs))
}

func (h *Handler) CancelJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseJobID(w, r)
	if !ok {
		return
	}

	job, err := h.svc.CancelJob(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, storage.ErrNotFound):
			respondError(w, http.StatusNotFound, "job not found")
		default:
			h.log.Error("cancel job error", "id", id, "err", err)
			respondError(w, http.StatusConflict, err.Error())
		}
		return
	}

	respondJSON(w, http.StatusOK, job)
}

func (h *Handler) ListDeadLettered(w http.ResponseWriter, r *http.Request) {
	limit := parseLimit(r, 50)

	jobs, err := h.svc.ListDeadLettered(r.Context(), limit)
	if err != nil {
		h.log.Error("list dead-lettered error", "err", err)
		respondError(w, http.StatusInternalServerError, "internal error")
		return
	}

	respondJSON(w, http.StatusOK, listResponse(jobs))
}

func listResponse[T any](items []T) map[string]any {
	if items == nil {
		items = []T{}
	}
	return map[string]any{"jobs": items, "count": len(items)}
}

func (h *Handler) RequeueJob(w http.ResponseWriter, r *http.Request) {
	id, ok := parseJobID(w, r)
	if !ok {
		return
	}

	job, err := h.svc.RequeueJob(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, service.ErrForbidden):
			respondError(w, http.StatusForbidden, err.Error())
		case errors.Is(err, storage.ErrNotFound):
			respondError(w, http.StatusNotFound, "job not found")
		case errors.Is(err, storage.ErrNotRequeueable):
			respondError(w, http.StatusConflict, err.Error())
		default:
			h.log.Error("requeue job error", "id", id, "err", err)
			respondError(w, http.StatusInternalServerError, "internal error")
		}
		return
	}

	respondJSON(w, http.StatusOK, job)
}

func (h *Handler) Metrics(w http.ResponseWriter, r *http.Request) {
	h.metricsH(w, r)
}

func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	respondJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

// helpers

type errorResponse struct {
	Error string `json:"error"`
}

func respondJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func respondError(w http.ResponseWriter, code int, msg string) {
	respondJSON(w, code, errorResponse{Error: msg})
}

func parseJobID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	// try to read id from request context (set by router)
	if v := r.Context().Value(ctxJobIDKey); v != nil {
		if s, ok := v.(string); ok {
			if id, err := uuid.Parse(s); err == nil {
				return id, true
			}
			respondError(w, http.StatusBadRequest, "invalid job ID format")
			return uuid.UUID{}, false
		}
	}

	// fallback: try to parse last path segment as uuid
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) > 0 {
		last := parts[len(parts)-1]
		if id, err := uuid.Parse(last); err == nil {
			return id, true
		}
	}

	respondError(w, http.StatusBadRequest, "invalid job ID format")
	return uuid.UUID{}, false
}

func parseLimit(r *http.Request, defaultVal int) int {
	s := r.URL.Query().Get("limit")
	if s == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(s)
	if err != nil || n <= 0 || n > 200 {
		return defaultVal
	}
	return n
}
