package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"codily/internal/model"
)

type imageResizePayload struct {
	SourceURL string `json:"source_url"`
	Width     int    `json:"width"`
	Height    int    `json:"height"`
	Format    string `json:"format"`
}

// "timeout" in source_url = retryable cdn error, "corrupt" = permanent
type ImageResizeHandler struct{}

func (h *ImageResizeHandler) Process(ctx context.Context, job *model.Job) (*Result, error) {
	var p imageResizePayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return nil, fmt.Errorf("invalid image_resize payload: %w", err)
	}

	if p.SourceURL == "" {
		return nil, fmt.Errorf("image_resize payload missing 'source_url'")
	}
	if p.Width <= 0 || p.Height <= 0 {
		return nil, fmt.Errorf("image_resize: width and height must be positive")
	}

	if strings.Contains(p.SourceURL, "timeout") {
		return nil, Retryable(fmt.Errorf("CDN fetch timeout for %s", p.SourceURL))
	}

	if strings.Contains(p.SourceURL, "corrupt") {
		return nil, fmt.Errorf("image file corrupt at %s", p.SourceURL)
	}

	format := p.Format
	if format == "" {
		format = "jpeg"
	}

	pixels := p.Width * p.Height
	latencyMs := 100 + (pixels/10000)%700
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(time.Duration(latencyMs) * time.Millisecond):
	}

	outputURL := fmt.Sprintf("https://cdn.example.com/resized/%d_%dx%d.%s",
		time.Now().UnixNano(), p.Width, p.Height, format)

	out, _ := json.Marshal(map[string]any{
		"output_url":    outputURL,
		"width":         p.Width,
		"height":        p.Height,
		"format":        format,
		"bytes":         p.Width * p.Height * 3,
		"processed_at":  time.Now().UTC().Format(time.RFC3339),
		"duration_ms":   latencyMs,
	})
	return &Result{Data: out}, nil
}
