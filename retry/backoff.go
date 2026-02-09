package retry

import (
	"time"
)

// Backoff defines the interface for backoff strategies
// Next returns the duration to wait before the next retry attempt
// attempt param is 0 based
type Backoff interface {
	Next(attempt int) time.Duration
}

// fixed delay backoff strategy.
type fixedBackoff struct {
	duration time.Duration
}

// exponential backoff strategy.
type exponentialBackoff struct {
	base time.Duration
}

func (f *fixedBackoff) Next(attempt int) time.Duration {
	return f.duration
}

// returns a Backoff that always waits the same duration between attempts
func Fixed(duration time.Duration) Backoff {
	if duration < 0 {
		duration = 0
	}
	return &fixedBackoff{duration: duration}
}

// Next returns the exponential delay for the given attempt.
func (e *exponentialBackoff) Next(attempt int) time.Duration {
	if attempt < 0 {
		attempt = 0
	}

	// capped to prevent overflow
	multiplier := int64(1)
	for i := 0; i < attempt && i < 62; i++ {
		multiplier *= 2
	}

	duration := e.base * time.Duration(multiplier)

	// Prevent overflow by capping at a some max
	const maxDuration = time.Hour
	if duration > maxDuration || duration < 0 {
		return maxDuration
	}

	return duration
}

// returns a Backoff that exponentially increases the delay between attempts.
// delay for attempt n is: base * 2^n
func Exponential(base time.Duration) Backoff {
	if base < 0 {
		base = 0
	}
	return &exponentialBackoff{base: base}
}
