package retry

import (
	"context"
	"errors"
	"time"
)

var (
	// returned when all retry attempts exhausted
	ErrMaxAttemptsExceeded = errors.New("max retry attempts exceeded")
)

// configuration for retry behavior.
type Config struct {
	maxAttempts int
	backoff     Backoff
	retryIf     func(error) bool
}

// functional option for configuring retry behavior.
type Option func(*Config)

// sets max number of attempts (including the initial attempt).
// defaults to 1, if maxAttempts < 1
func WithMaxAttempts(maxAttempts int) Option {
	return func(c *Config) {
		if maxAttempts < 1 {
			maxAttempts = 1
		}
		c.maxAttempts = maxAttempts
	}
}

// sets backoff strategy to use between retry attempts.
func WithBackoff(backoff Backoff) Option {
	return func(c *Config) {
		c.backoff = backoff
	}
}

// sets predicate function to determine if an error should trigger a retry
// If function returns false, error is returned immediately without retrying
// If not set, all errors trigger retries (up to maxAttempts)
func WithRetryIf(fn func(error) bool) Option {
	return func(c *Config) {
		c.retryIf = fn
	}
}

// Following Do function, executes the provided function with retry logic based on the given options.
// It returns nil if the function succeeds, or an error if all retry attempts are exhausted
// or the context is cancelled.
//
// The function respects context cancellation and will return immediately if the context
// is cancelled before or during execution.
//
// Default behavior (no options):
//   - Maximum 3 attempts
//   - No backoff delay
//   - Retry on all errors
func Do(ctx context.Context, fn func(context.Context) error, opts ...Option) error {
	// Apply default configuration
	cfg := Config{
		maxAttempts: 3,
		backoff:     Fixed(0),
		retryIf:     nil,
	}

	// Apply user options
	for _, opt := range opts {
		opt(&cfg)
	}

	var lastErr error

	for attempt := 0; attempt < cfg.maxAttempts; attempt++ {
		// Check context cancellation before each attempt
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		// Execute the function
		err := fn(ctx)
		if err == nil {
			return nil
		}

		lastErr = err

		// Check if we should retry this error
		if cfg.retryIf != nil && !cfg.retryIf(err) {
			return err
		}

		// Don't sleep after the last attempt
		if attempt < cfg.maxAttempts-1 {
			delay := cfg.backoff.Next(attempt)
			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return ctx.Err()
				case <-timer.C:
				}
			}
		}
	}

	// All attempts exhausted
	return errors.Join(ErrMaxAttemptsExceeded, lastErr)
}
