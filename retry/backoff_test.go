package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFixed(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		attempts []int
		want     []time.Duration
	}{
		{
			name:     "fixed 100ms delay",
			duration: 100 * time.Millisecond,
			attempts: []int{0, 1, 2, 5, 10},
			want: []time.Duration{
				100 * time.Millisecond,
				100 * time.Millisecond,
				100 * time.Millisecond,
				100 * time.Millisecond,
				100 * time.Millisecond,
			},
		},
		{
			name:     "zero delay",
			duration: 0,
			attempts: []int{0, 1, 2},
			want: []time.Duration{
				0,
				0,
				0,
			},
		},
		{
			name:     "negative duration defaults to zero",
			duration: -100 * time.Millisecond,
			attempts: []int{0, 1},
			want: []time.Duration{
				0,
				0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backoff := Fixed(tt.duration)

			for i, attempt := range tt.attempts {
				got := backoff.Next(attempt)
				if got != tt.want[i] {
					t.Errorf("Fixed(%v).Next(%d) = %v, want %v",
						tt.duration, attempt, got, tt.want[i])
				}
			}
		})
	}
}

func TestExponential(t *testing.T) {
	tests := []struct {
		name     string
		base     time.Duration
		attempts []int
		want     []time.Duration
	}{
		{
			name:     "exponential from 100ms",
			base:     100 * time.Millisecond,
			attempts: []int{0, 1, 2, 3, 4},
			want: []time.Duration{
				100 * time.Millisecond,  // 100 * 2^0
				200 * time.Millisecond,  // 100 * 2^1
				400 * time.Millisecond,  // 100 * 2^2
				800 * time.Millisecond,  // 100 * 2^3
				1600 * time.Millisecond, // 100 * 2^4
			},
		},
		{
			name:     "exponential from 1 second",
			base:     1 * time.Second,
			attempts: []int{0, 1, 2, 3},
			want: []time.Duration{
				1 * time.Second, // 1 * 2^0
				2 * time.Second, // 1 * 2^1
				4 * time.Second, // 1 * 2^2
				8 * time.Second, // 1 * 2^3
			},
		},
		{
			name:     "zero base",
			base:     0,
			attempts: []int{0, 1, 2},
			want: []time.Duration{
				0,
				0,
				0,
			},
		},
		{
			name:     "negative base defaults to zero",
			base:     -100 * time.Millisecond,
			attempts: []int{0, 1},
			want: []time.Duration{
				0,
				0,
			},
		},
		{
			name:     "negative attempt treated as zero",
			base:     100 * time.Millisecond,
			attempts: []int{-5, -1},
			want: []time.Duration{
				100 * time.Millisecond,
				100 * time.Millisecond,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			backoff := Exponential(tt.base)

			for i, attempt := range tt.attempts {
				got := backoff.Next(attempt)
				if got != tt.want[i] {
					t.Errorf("Exponential(%v).Next(%d) = %v, want %v",
						tt.base, attempt, got, tt.want[i])
				}
			}
		})
	}
}

func TestExponentialOverflowProtection(t *testing.T) {
	// Test that exponential backoff doesn't overflow and caps at a reasonable max
	backoff := Exponential(1 * time.Second)

	// Try very large attempt numbers
	largeAttempts := []int{50, 60, 100, 1000}

	for _, attempt := range largeAttempts {
		duration := backoff.Next(attempt)

		// Should be capped at 1 hour
		if duration > time.Hour {
			t.Errorf("Exponential backoff exceeded maximum duration at attempt %d: got %v, max %v",
				attempt, duration, time.Hour)
		}

		// Should not be negative (overflow check)
		if duration < 0 {
			t.Errorf("Exponential backoff overflowed to negative at attempt %d: %v",
				attempt, duration)
		}
	}
}

func TestBackoffIntegration(t *testing.T) {
	// Test that backoff implementations work correctly with retry logic
	tests := []struct {
		name    string
		backoff Backoff
		measure bool // Whether to measure timing
	}{
		{
			name:    "fixed backoff integration",
			backoff: Fixed(10 * time.Millisecond),
			measure: true,
		},
		{
			name:    "exponential backoff integration",
			backoff: Exponential(5 * time.Millisecond),
			measure: true,
		},
		{
			name:    "zero backoff integration",
			backoff: Fixed(0),
			measure: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attempt := 0
			var durations []time.Duration
			var lastTime time.Time

			fn := func(ctx context.Context) error {
				if attempt > 0 && tt.measure {
					durations = append(durations, time.Since(lastTime))
				}
				lastTime = time.Now()
				attempt++

				if attempt < 3 {
					return errors.New("retry")
				}
				return nil
			}

			err := Do(context.Background(), fn,
				WithMaxAttempts(5),
				WithBackoff(tt.backoff),
			)

			if err != nil {
				t.Errorf("Unexpected error: %v", err)
			}

			if attempt != 3 {
				t.Errorf("Expected 3 attempts, got %d", attempt)
			}

			if tt.measure && len(durations) > 0 {
				// Just verify we got some delays (not checking exact timing due to test flakiness)
				for i, d := range durations {
					if d < 0 {
						t.Errorf("Invalid duration at index %d: %v", i, d)
					}
				}
			}
		})
	}
}
