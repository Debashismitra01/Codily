package retry_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"codily/internal/retry"
)


func TestNextDelay_ExponentialBackoff(t *testing.T) {
	p := &retry.Policy{
		MaxRetries: 5,
		BaseDelay:  2 * time.Second,
		MaxDelay:   60 * time.Second,
	}

	// delay = BaseDelay * 2^attempt
	assert.Equal(t, 2*time.Second, p.NextDelay(0), "attempt 0: 2s")
	assert.Equal(t, 4*time.Second, p.NextDelay(1), "attempt 1: 4s")
	assert.Equal(t, 8*time.Second, p.NextDelay(2), "attempt 2: 8s")
	assert.Equal(t, 16*time.Second, p.NextDelay(3), "attempt 3: 16s")
	assert.Equal(t, 32*time.Second, p.NextDelay(4), "attempt 4: 32s")
	// Capped at MaxDelay.
	assert.Equal(t, 60*time.Second, p.NextDelay(5), "attempt 5: capped at 60s")
	assert.Equal(t, 60*time.Second, p.NextDelay(10), "attempt 10: capped at 60s")
}

func TestNextDelay_NegativeAttempt(t *testing.T) {
	p := &retry.Policy{BaseDelay: 2 * time.Second, MaxDelay: 60 * time.Second}
	// Negative attempt should behave like attempt 0.
	assert.Equal(t, 2*time.Second, p.NextDelay(-1))
}

