package processor

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"codily/internal/model"
)

type emailPayload struct {
	To      string `json:"to"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// "flaky" in to = retryable smtp error, "fail" = permanent, missing to = bad payload
type EmailHandler struct{}

func (h *EmailHandler) Process(ctx context.Context, job *model.Job) (*Result, error) {
	var p emailPayload
	if err := json.Unmarshal(job.Payload, &p); err != nil {
		return nil, fmt.Errorf("invalid email payload: %w", err)
	}

	if p.To == "" {
		return nil, fmt.Errorf("email payload missing 'to' field")
	}

	if strings.Contains(p.To, "flaky") {
		return nil, Retryable(fmt.Errorf("SMTP connection timeout for %s", p.To))
	}

	if strings.Contains(p.To, "fail") {
		return nil, fmt.Errorf("email delivery permanently rejected for %s", p.To)
	}

	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(simulateLatency(5, 50)):
	}

	out, _ := json.Marshal(map[string]any{
		"message_id":  fmt.Sprintf("msg_%d", time.Now().UnixNano()),
		"to":          p.To,
		"subject":     p.Subject,
		"delivered_at": time.Now().UTC().Format(time.RFC3339),
	})
	return &Result{Data: out}, nil
}
