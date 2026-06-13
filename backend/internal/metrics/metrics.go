package metrics

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/redis/go-redis/v9"

	"codily/internal/tenant"
)

// shared keys so api and worker both write to the same counters
const (
	keySubmitted     = "codily:metrics:submitted"
	keyProcessed     = "codily:metrics:processed"
	keyFailed        = "codily:metrics:failed"
	keyRetried       = "codily:metrics:retried"
	keyDurationMs    = "codily:metrics:duration_ms"
	keyDurationCount = "codily:metrics:duration_count"
)

// nil-safe — nil *Counters just no-ops, handy in tests
type Counters struct {
	client redis.Cmdable
}

func NewCounters(client redis.Cmdable) *Counters {
	return &Counters{client: client}
}

func scopedKey(ctx context.Context, key string) string {
	if tenantID, ok := tenant.IDFromContext(ctx); ok {
		return fmt.Sprintf("%s:%s", key, tenantID)
	}
	return key
}

func (c *Counters) IncSubmitted(ctx context.Context) {
	if c == nil {
		return
	}
	c.client.Incr(ctx, scopedKey(ctx, keySubmitted))
}

func (c *Counters) IncProcessed(ctx context.Context, durationMs int64) {
	if c == nil {
		return
	}
	pipe := c.client.Pipeline()
	pipe.Incr(ctx, scopedKey(ctx, keyProcessed))
	pipe.IncrBy(ctx, scopedKey(ctx, keyDurationMs), durationMs)
	pipe.Incr(ctx, scopedKey(ctx, keyDurationCount))
	pipe.Exec(ctx) //nolint:errcheck
}

func (c *Counters) IncFailed(ctx context.Context, durationMs int64) {
	if c == nil {
		return
	}
	pipe := c.client.Pipeline()
	pipe.Incr(ctx, scopedKey(ctx, keyFailed))
	pipe.IncrBy(ctx, scopedKey(ctx, keyDurationMs), durationMs)
	pipe.Incr(ctx, scopedKey(ctx, keyDurationCount))
	pipe.Exec(ctx) //nolint:errcheck
}

func (c *Counters) IncRetried(ctx context.Context, durationMs int64) {
	if c == nil {
		return
	}
	pipe := c.client.Pipeline()
	pipe.Incr(ctx, scopedKey(ctx, keyRetried))
	pipe.IncrBy(ctx, scopedKey(ctx, keyDurationMs), durationMs)
	pipe.Incr(ctx, scopedKey(ctx, keyDurationCount))
	pipe.Exec(ctx) //nolint:errcheck
}

func (c *Counters) getInt(ctx context.Context, key string) int64 {
	v, _ := c.client.Get(ctx, key).Int64()
	return v
}

type snapshot struct {
	Submitted               int64   `json:"jobs_submitted_total"`
	Processed               int64   `json:"jobs_processed_total"`
	Failed                  int64   `json:"jobs_failed_total"`
	Retried                 int64   `json:"jobs_retried_total"`
	QueueDepth              int64   `json:"queue_depth"`
	AvgProcessingDurationMs float64 `json:"avg_processing_duration_ms"`
}

func (c *Counters) Handler(queueDepth func(context.Context) (int64, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		depth, _ := queueDepth(ctx)

		var avgMs float64
		if c != nil {
			if count := c.getInt(ctx, scopedKey(ctx, keyDurationCount)); count > 0 {
				avgMs = float64(c.getInt(ctx, scopedKey(ctx, keyDurationMs))) / float64(count)
			}
		}

		var sub, proc, fail, ret int64
		if c != nil {
			sub = c.getInt(ctx, scopedKey(ctx, keySubmitted))
			proc = c.getInt(ctx, scopedKey(ctx, keyProcessed))
			fail = c.getInt(ctx, scopedKey(ctx, keyFailed))
			ret = c.getInt(ctx, scopedKey(ctx, keyRetried))
		}

		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snapshot{
			Submitted:               sub,
			Processed:               proc,
			Failed:                  fail,
			Retried:                 ret,
			QueueDepth:              depth,
			AvgProcessingDurationMs: avgMs,
		})
	}
}
