package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"codily/internal/model"
)

type dataTransformPayload struct {
	Operation string         `json:"operation"`
	Data      map[string]any `json:"data"`
}

// ops: uppercase, lowercase, invert, normalize — "slow_fail" triggers a retryable error
type DataTransformHandler struct{}

func (h *DataTransformHandler) Process(ctx context.Context, job *model.Job) (*Result, error) {
	var p dataTransformPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return nil, fmt.Errorf("invalid data_transform payload: %w", err)
	}

	if p.Operation == "" {
		return nil, fmt.Errorf("data_transform: 'operation' is required")
	}
	if len(p.Data) == 0 {
		return nil, fmt.Errorf("data_transform: 'data' is required and must be non-empty")
	}

	if p.Operation == "slow_fail" {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(simulateLatency(50, 200)):
		}
		return nil, Retryable(fmt.Errorf("downstream transform service unavailable"))
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(simulateLatency(10, 80)):
	}

	var transformed map[string]any
	var err error

	switch p.Operation {
	case "uppercase":
		transformed = transformStrings(p.Data, strings.ToUpper)
	case "lowercase":
		transformed = transformStrings(p.Data, strings.ToLower)
	case "invert":
		transformed, err = invertMap(p.Data)
		if err != nil {
			return nil, fmt.Errorf("data_transform invert: %w", err)
		}
	case "normalize":
		transformed = transformStrings(p.Data, normalizeString)
	default:
		return nil, fmt.Errorf("data_transform: unsupported operation %q", p.Operation)
	}

	out, _ := json.Marshal(map[string]any{
		"operation":    p.Operation,
		"input_keys":   len(p.Data),
		"output_keys":  len(transformed),
		"result":       transformed,
		"processed_at": time.Now().UTC().Format(time.RFC3339),
	})
	return &Result{Data: out}, nil
}

func transformStrings(data map[string]any, fn func(string) string) map[string]any {
	out := make(map[string]any, len(data))
	for k, v := range data {
		if s, ok := v.(string); ok {
			out[k] = fn(s)
		} else {
			out[k] = v
		}
	}
	return out
}

func invertMap(data map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(data))
	for k, v := range data {
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("value for key %q is not a string; cannot invert", k)
		}
		out[s] = k
	}
	return out, nil
}

func normalizeString(s string) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}
