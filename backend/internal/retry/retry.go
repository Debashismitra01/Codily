package retry

import (
	"math"
	"time"
)

type Policy struct {
	MaxRetries int
	BaseDelay  time.Duration
	MaxDelay   time.Duration
}


// min(BaseDelay * 2^attempt, MaxDelay), attempt is 0-indexed
func (p *Policy) NextDelay(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}
	multiplier := math.Pow(2, float64(attempt))
	delay := time.Duration(float64(p.BaseDelay) * multiplier)
	if delay > p.MaxDelay {
		delay = p.MaxDelay
	}
	return delay
}

