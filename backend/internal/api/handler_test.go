package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codily/internal/api"
	"codily/internal/model"
	"codily/internal/service"
	"codily/internal/storage"
)

// --- mock service ---

type mockService struct {
	submitFn          func(ctx context.Context, req *model.SubmitRequest) (*model.SubmitResponse, error)
	getFn             func(ctx context.Context, id uuid.UUID) (*model.Job, error)
	listJobsFn        func(ctx context.Context, status model.Status, jobType string, limit int) ([]*model.JobSummary, error)
	listDeadFn        func(ctx context.Context, limit int) ([]*model.JobSummary, error)
	requeueFn         func(ctx context.Context, id uuid.UUID) (*model.Job, error)
	cancelFn          func(ctx context.Context, id uuid.UUID) (*model.Job, error)
}

func (m *mockService) Submit(ctx context.Context, req *model.SubmitRequest) (*model.SubmitResponse, error) {
	return m.submitFn(ctx, req)
}
func (m *mockService) GetJob(ctx context.Context, id uuid.UUID) (*model.Job, error) {
	return m.getFn(ctx, id)
}
func (m *mockService) ListJobs(ctx context.Context, status model.Status, jobType string, limit int) ([]*model.JobSummary, error) {
	if m.listJobsFn != nil {
		return m.listJobsFn(ctx, status, jobType, limit)
	}
	return nil, nil
}
func (m *mockService) ListDeadLettered(ctx context.Context, limit int) ([]*model.JobSummary, error) {
	if m.listDeadFn != nil {
		return m.listDeadFn(ctx, limit)
	}
	return nil, nil
}
func (m *mockService) RequeueJob(ctx context.Context, id uuid.UUID) (*model.Job, error) {
	if m.requeueFn != nil {
		return m.requeueFn(ctx, id)
	}
	return nil, nil
}

func (m *mockService) CancelJob(ctx context.Context, id uuid.UUID) (*model.Job, error) {
	if m.cancelFn != nil {
		return m.cancelFn(ctx, id)
	}
	return nil, nil
}

func newTestServer(t *testing.T, svc service.Servicer) *httptest.Server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	noopDepth := func(context.Context) (int64, error) { return 0, nil }
	h := api.NewHandler(svc, nil, noopDepth, log)
	router := api.NewRouter(h, nil, log, nil)
	return httptest.NewServer(router)
}

// --- health / ready ---

func TestHealthEndpoint(t *testing.T) {
	svc := &mockService{}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/health")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]string
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, "ok", body["status"])
}

func TestReadyEndpoint(t *testing.T) {
	svc := &mockService{}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/ready")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// --- POST /jobs ---

func TestSubmitJob_InvalidJSON(t *testing.T) {
	svc := &mockService{}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/jobs", "application/json", bytes.NewBufferString("{bad json"))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSubmitJob_ServiceError(t *testing.T) {
	svc := &mockService{
		submitFn: func(_ context.Context, req *model.SubmitRequest) (*model.SubmitResponse, error) {
			return nil, assert.AnError
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	body := `{"type":"email","payload":{"to":"x@x.com"}}`
	resp, err := http.Post(srv.URL+"/jobs", "application/json", bytes.NewBufferString(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestSubmitJob_Success(t *testing.T) {
	jobID := uuid.New()
	now := time.Now().UTC()
	svc := &mockService{
		submitFn: func(_ context.Context, req *model.SubmitRequest) (*model.SubmitResponse, error) {
			assert.Equal(t, "email", req.Type)
			return &model.SubmitResponse{
				JobID:     jobID,
				Status:    model.StatusPending,
				CreatedAt: now,
			}, nil
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	body := `{"type":"email","payload":{"to":"x@x.com","subject":"Hi","body":"World"}}`
	resp, err := http.Post(srv.URL+"/jobs", "application/json", bytes.NewBufferString(body))
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	var out model.SubmitResponse
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	assert.Equal(t, jobID, out.JobID)
	assert.Equal(t, model.StatusPending, out.Status)
}

// --- GET /jobs/{id} ---

func TestGetJob_InvalidUUID(t *testing.T) {
	svc := &mockService{}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/jobs/not-a-valid-uuid")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestGetJob_NotFound(t *testing.T) {
	svc := &mockService{
		getFn: func(_ context.Context, _ uuid.UUID) (*model.Job, error) {
			return nil, storage.ErrNotFound
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/jobs/" + uuid.New().String())
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusNotFound, resp.StatusCode)
}

func TestGetJob_Success(t *testing.T) {
	jobID := uuid.New()
	now := time.Now().UTC()
	job := &model.Job{
		ID:         jobID,
		Type:       "email",
		Status:     model.StatusSuccess,
		Payload:    []byte(`{"to":"x@x.com"}`),
		RetryCount: 0,
		MaxRetries: 3,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	svc := &mockService{
		getFn: func(_ context.Context, id uuid.UUID) (*model.Job, error) {
			assert.Equal(t, jobID, id)
			return job, nil
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/jobs/" + jobID.String())
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var out model.Job
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&out))
	assert.Equal(t, jobID, out.ID)
	assert.Equal(t, model.StatusSuccess, out.Status)
}

// --- GET /jobs ---

func TestListJobs_NoFilter(t *testing.T) {
	jobs := []*model.JobSummary{{ID: uuid.New(), Type: "email", Status: model.StatusSuccess}}
	svc := &mockService{
		listJobsFn: func(_ context.Context, status model.Status, jobType string, limit int) ([]*model.JobSummary, error) {
			assert.Equal(t, model.Status(""), status)
			return jobs, nil
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/jobs")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, float64(1), body["count"])
}

func TestListJobs_WithStatusFilter(t *testing.T) {
	svc := &mockService{
		listJobsFn: func(_ context.Context, status model.Status, jobType string, _ int) ([]*model.JobSummary, error) {
			assert.Equal(t, model.StatusPending, status)
			assert.Equal(t, "email", jobType)
			return nil, nil
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/jobs?status=pending&limit=10")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestListJobs_InvalidStatus(t *testing.T) {
	svc := &mockService{}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/jobs?status=bogus")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestCancelJob_Success(t *testing.T) {
	jobID := uuid.New()
	job := &model.Job{ID: jobID, Status: model.StatusCancelled}
	svc := &mockService{
		cancelFn: func(_ context.Context, id uuid.UUID) (*model.Job, error) {
			assert.Equal(t, jobID, id)
			return job, nil
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	req, err := http.NewRequest(http.MethodPost, srv.URL+"/jobs/"+jobID.String()+"/cancel", nil)
	require.NoError(t, err)
	req.Header.Set("X-Tenant-ID", "demo")
	req.Header.Set("X-Tenant-Role", "owner")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

// --- GET /jobs/dead ---

func TestListDeadLettered(t *testing.T) {
	dead := []*model.JobSummary{
		{ID: uuid.New(), Type: "email", Status: model.StatusDeadLettered},
		{ID: uuid.New(), Type: "image_resize", Status: model.StatusDeadLettered},
	}
	svc := &mockService{
		listDeadFn: func(_ context.Context, limit int) ([]*model.JobSummary, error) {
			return dead, nil
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/jobs/dead")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, float64(2), body["count"])
}

// --- POST /jobs/{id}/requeue ---

func TestRequeueJob_Success(t *testing.T) {
	jobID := uuid.New()
	now := time.Now().UTC()
	job := &model.Job{ID: jobID, Status: model.StatusPending, CreatedAt: now, UpdatedAt: now}
	svc := &mockService{
		requeueFn: func(_ context.Context, id uuid.UUID) (*model.Job, error) {
			assert.Equal(t, jobID, id)
			return job, nil
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/jobs/"+jobID.String()+"/requeue", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)
}

func TestRequeueJob_NotRequeueable(t *testing.T) {
	svc := &mockService{
		requeueFn: func(_ context.Context, _ uuid.UUID) (*model.Job, error) {
			return nil, storage.ErrNotRequeueable
		},
	}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/jobs/"+uuid.New().String()+"/requeue", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusConflict, resp.StatusCode)
}

func TestRequeueJob_InvalidUUID(t *testing.T) {
	svc := &mockService{}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Post(srv.URL+"/jobs/bad-id/requeue", "application/json", nil)
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// --- GET /metrics ---

func TestMetricsEndpoint(t *testing.T) {
	svc := &mockService{}
	srv := newTestServer(t, svc)
	defer srv.Close()

	resp, err := http.Get(srv.URL + "/metrics")
	require.NoError(t, err)
	defer resp.Body.Close()
	assert.Equal(t, http.StatusOK, resp.StatusCode)

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Contains(t, body, "jobs_submitted_total")
	assert.Contains(t, body, "jobs_processed_total")
	assert.Contains(t, body, "jobs_failed_total")
	assert.Contains(t, body, "jobs_retried_total")
	assert.Contains(t, body, "queue_depth")
	assert.Contains(t, body, "avg_processing_duration_ms")
}

// compile-time check: mockService satisfies service.Servicer
var _ service.Servicer = (*mockService)(nil)
