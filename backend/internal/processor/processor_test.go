package processor_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"codily/internal/model"
	"codily/internal/processor"
)

func makeJob(t *testing.T, jobType string, payload any) *model.Job {
	t.Helper()
	b, err := json.Marshal(payload)
	require.NoError(t, err)
	return &model.Job{
		ID:      uuid.New(),
		Type:    jobType,
		Payload: b,
	}
}

// --- EmailHandler tests ---

func TestEmailHandler_Success(t *testing.T) {
	h := &processor.EmailHandler{}
	job := makeJob(t, "email", map[string]string{
		"to":      "user@example.com",
		"subject": "Hello",
		"body":    "World",
	})
	result, err := h.Process(context.Background(), job)
	require.NoError(t, err)
	require.NotNil(t, result)

	var out map[string]any
	require.NoError(t, json.Unmarshal(result.Data, &out))
	assert.Equal(t, "user@example.com", out["to"])
	assert.NotEmpty(t, out["message_id"])
}

func TestEmailHandler_MissingTo(t *testing.T) {
	h := &processor.EmailHandler{}
	job := makeJob(t, "email", map[string]string{"subject": "Hello"})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.False(t, processor.IsRetryable(err), "missing 'to' should be a permanent failure")
}

func TestEmailHandler_FlakyIsRetryable(t *testing.T) {
	h := &processor.EmailHandler{}
	job := makeJob(t, "email", map[string]string{"to": "flaky@example.com", "subject": "Hi"})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.True(t, processor.IsRetryable(err), "'flaky' address should trigger retryable error")
}

func TestEmailHandler_PermanentFail(t *testing.T) {
	h := &processor.EmailHandler{}
	job := makeJob(t, "email", map[string]string{"to": "fail@example.com"})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.False(t, processor.IsRetryable(err), "'fail' address should be permanent")
}

// --- ImageResizeHandler tests ---

func TestImageResizeHandler_Success(t *testing.T) {
	h := &processor.ImageResizeHandler{}
	job := makeJob(t, "image_resize", map[string]any{
		"source_url": "https://cdn.example.com/photo.jpg",
		"width":      800,
		"height":     600,
		"format":     "webp",
	})
	result, err := h.Process(context.Background(), job)
	require.NoError(t, err)
	require.NotNil(t, result)

	var out map[string]any
	require.NoError(t, json.Unmarshal(result.Data, &out))
	assert.Equal(t, float64(800), out["width"])
	assert.Equal(t, float64(600), out["height"])
	assert.Equal(t, "webp", out["format"])
}

func TestImageResizeHandler_MissingURL(t *testing.T) {
	h := &processor.ImageResizeHandler{}
	job := makeJob(t, "image_resize", map[string]any{"width": 100, "height": 100})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.False(t, processor.IsRetryable(err))
}

func TestImageResizeHandler_TimeoutIsRetryable(t *testing.T) {
	h := &processor.ImageResizeHandler{}
	job := makeJob(t, "image_resize", map[string]any{
		"source_url": "https://cdn.example.com/timeout_large.jpg",
		"width":      100,
		"height":     100,
	})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.True(t, processor.IsRetryable(err))
}

func TestImageResizeHandler_CorruptIsPermanent(t *testing.T) {
	h := &processor.ImageResizeHandler{}
	job := makeJob(t, "image_resize", map[string]any{
		"source_url": "https://cdn.example.com/corrupt.jpg",
		"width":      100,
		"height":     100,
	})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.False(t, processor.IsRetryable(err))
}

// --- DataTransformHandler tests ---

func TestDataTransformHandler_Uppercase(t *testing.T) {
	h := &processor.DataTransformHandler{}
	job := makeJob(t, "data_transform", map[string]any{
		"operation": "uppercase",
		"data":      map[string]any{"name": "alice", "city": "london"},
	})
	result, err := h.Process(context.Background(), job)
	require.NoError(t, err)
	require.NotNil(t, result)

	var out map[string]any
	require.NoError(t, json.Unmarshal(result.Data, &out))
	resultMap, ok := out["result"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "ALICE", resultMap["name"])
	assert.Equal(t, "LONDON", resultMap["city"])
}

func TestDataTransformHandler_Invert(t *testing.T) {
	h := &processor.DataTransformHandler{}
	job := makeJob(t, "data_transform", map[string]any{
		"operation": "invert",
		"data":      map[string]any{"a": "1", "b": "2"},
	})
	result, err := h.Process(context.Background(), job)
	require.NoError(t, err)
	var out map[string]any
	require.NoError(t, json.Unmarshal(result.Data, &out))
	resultMap := out["result"].(map[string]any)
	assert.Equal(t, "a", resultMap["1"])
	assert.Equal(t, "b", resultMap["2"])
}

func TestDataTransformHandler_UnsupportedOperation(t *testing.T) {
	h := &processor.DataTransformHandler{}
	job := makeJob(t, "data_transform", map[string]any{
		"operation": "foobar",
		"data":      map[string]any{"x": "y"},
	})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.False(t, processor.IsRetryable(err))
}

func TestDataTransformHandler_SlowFailIsRetryable(t *testing.T) {
	h := &processor.DataTransformHandler{}
	job := makeJob(t, "data_transform", map[string]any{
		"operation": "slow_fail",
		"data":      map[string]any{"x": "y"},
	})
	_, err := h.Process(context.Background(), job)
	require.Error(t, err)
	assert.True(t, processor.IsRetryable(err))
}

// --- Registry tests ---

func TestRegistry_DefaultHandlers(t *testing.T) {
	reg := processor.DefaultRegistry()
	for _, typ := range []string{"email", "image_resize", "data_transform"} {
		_, ok := reg.Get(typ)
		assert.True(t, ok, "expected handler for type %q", typ)
	}
	_, ok := reg.Get("unknown_type")
	assert.False(t, ok)
}

// --- Error helpers ---

func TestIsRetryable(t *testing.T) {
	retryErr := processor.Retryable(assert.AnError)
	assert.True(t, processor.IsRetryable(retryErr))
	assert.False(t, processor.IsRetryable(assert.AnError))
}
