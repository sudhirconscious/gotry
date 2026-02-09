package retry

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDo(t *testing.T) {
	tests := []struct {
		name          string
		fn            func(context.Context) error
		opts          []Option
		wantErr       bool
		wantAttempts  int
		expectTimeout bool
	}{
		{
			name: "success on first attempt",
			fn: func(ctx context.Context) error {
				return nil
			},
			opts:         nil,
			wantErr:      false,
			wantAttempts: 1,
		},
		{
			name: "success on second attempt",
			fn: func() func(context.Context) error {
				attempt := 0
				return func(ctx context.Context) error {
					attempt++
					if attempt < 2 {
						return errors.New("temporary error")
					}
					return nil
				}
			}(),
			opts:         []Option{WithMaxAttempts(3)},
			wantErr:      false,
			wantAttempts: 2,
		},
		{
			name: "all attempts fail",
			fn: func(ctx context.Context) error {
				return errors.New("permanent error")
			},
			opts:         []Option{WithMaxAttempts(3)},
			wantErr:      true,
			wantAttempts: 3,
		},
		{
			name: "retry with fixed backoff",
			fn: func() func(context.Context) error {
				attempt := 0
				return func(ctx context.Context) error {
					attempt++
					if attempt < 3 {
						return errors.New("temporary error")
					}
					return nil
				}
			}(),
			opts: []Option{
				WithMaxAttempts(5),
				WithBackoff(Fixed(10 * time.Millisecond)),
			},
			wantErr:      false,
			wantAttempts: 3,
		},
		{
			name: "retry with exponential backoff",
			fn: func() func(context.Context) error {
				attempt := 0
				return func(ctx context.Context) error {
					attempt++
					if attempt < 2 {
						return errors.New("temporary error")
					}
					return nil
				}
			}(),
			opts: []Option{
				WithMaxAttempts(3),
				WithBackoff(Exponential(5 * time.Millisecond)),
			},
			wantErr:      false,
			wantAttempts: 2,
		},
		{
			name: "retryIf prevents retry on specific error",
			fn: func(ctx context.Context) error {
				return errors.New("fatal error")
			},
			opts: []Option{
				WithMaxAttempts(5),
				WithRetryIf(func(err error) bool {
					return err.Error() != "fatal error"
				}),
			},
			wantErr:      true,
			wantAttempts: 1,
		},
		{
			name: "retryIf allows retry on specific error",
			fn: func() func(context.Context) error {
				attempt := 0
				return func(ctx context.Context) error {
					attempt++
					if attempt < 3 {
						return errors.New("retryable error")
					}
					return nil
				}
			}(),
			opts: []Option{
				WithMaxAttempts(5),
				WithRetryIf(func(err error) bool {
					return err.Error() == "retryable error"
				}),
			},
			wantErr:      false,
			wantAttempts: 3,
		},
		{
			name: "zero max attempts defaults to 1",
			fn: func(ctx context.Context) error {
				return errors.New("error")
			},
			opts: []Option{
				WithMaxAttempts(0),
			},
			wantErr:      true,
			wantAttempts: 1,
		},
		{
			name: "negative max attempts defaults to 1",
			fn: func(ctx context.Context) error {
				return errors.New("error")
			},
			opts: []Option{
				WithMaxAttempts(-5),
			},
			wantErr:      true,
			wantAttempts: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			err := Do(ctx, tt.fn, tt.opts...)

			if (err != nil) != tt.wantErr {
				t.Errorf("Do() error = %v, wantErr %v", err, tt.wantErr)
			}

			if tt.wantErr && err != nil && !errors.Is(err, ErrMaxAttemptsExceeded) && !tt.expectTimeout {
				// For retryIf cases where we exit early, we shouldn't get ErrMaxAttemptsExceeded
				hasRetryIf := false
				for _, opt := range tt.opts {
					cfg := &Config{}
					opt(cfg)
					if cfg.retryIf != nil {
						hasRetryIf = true
						break
					}
				}
				if !hasRetryIf && tt.wantAttempts > 1 {
					if !errors.Is(err, ErrMaxAttemptsExceeded) {
						t.Errorf("Expected ErrMaxAttemptsExceeded in error chain, got: %v", err)
					}
				}
			}
		})
	}
}

func TestDoContextCancellation(t *testing.T) {
	tests := []struct {
		name         string
		cancelBefore bool
		cancelDuring bool
		expectedErr  error
		maxAttempts  int
		backoffDelay time.Duration
	}{
		{
			name:         "context cancelled before execution",
			cancelBefore: true,
			expectedErr:  context.Canceled,
			maxAttempts:  3,
		},
		{
			name:         "context cancelled during backoff",
			cancelDuring: true,
			expectedErr:  context.Canceled,
			maxAttempts:  3,
			backoffDelay: 100 * time.Millisecond,
		},
		{
			name:         "context timeout during retry",
			cancelDuring: true,
			expectedErr:  context.DeadlineExceeded,
			maxAttempts:  10,
			backoffDelay: 50 * time.Millisecond,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var ctx context.Context
			var cancel context.CancelFunc

			if tt.name == "context timeout during retry" {
				ctx, cancel = context.WithTimeout(context.Background(), 30*time.Millisecond)
			} else {
				ctx, cancel = context.WithCancel(context.Background())
			}
			defer cancel()

			if tt.cancelBefore {
				cancel()
			}

			attempt := 0
			fn := func(ctx context.Context) error {
				attempt++
				if tt.cancelDuring && attempt == 1 {
					// Cancel after first attempt, during backoff
					go func() {
						time.Sleep(10 * time.Millisecond)
						if tt.name != "context timeout during retry" {
							cancel()
						}
					}()
				}
				return errors.New("retry error")
			}

			opts := []Option{
				WithMaxAttempts(tt.maxAttempts),
			}
			if tt.backoffDelay > 0 {
				opts = append(opts, WithBackoff(Fixed(tt.backoffDelay)))
			}

			err := Do(ctx, fn, opts...)

			if !errors.Is(err, tt.expectedErr) {
				t.Errorf("Do() error = %v, want %v", err, tt.expectedErr)
			}
		})
	}
}

func TestDoRespectsFunctionContextCheck(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())

	attempt := 0
	fn := func(ctx context.Context) error {
		attempt++
		if attempt == 2 {
			cancel()
		}
		// Function checks context itself
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
			return errors.New("retry error")
		}
	}

	err := Do(ctx, fn, WithMaxAttempts(5))

	if !errors.Is(err, context.Canceled) {
		t.Errorf("Expected context.Canceled, got: %v", err)
	}
}

func TestDoErrMaxAttemptsExceeded(t *testing.T) {
	ctx := context.Background()
	originalErr := errors.New("original error")

	fn := func(ctx context.Context) error {
		return originalErr
	}

	err := Do(ctx, fn, WithMaxAttempts(3))

	if !errors.Is(err, ErrMaxAttemptsExceeded) {
		t.Errorf("Expected ErrMaxAttemptsExceeded in error chain")
	}

	if !errors.Is(err, originalErr) {
		t.Errorf("Expected original error in error chain")
	}
}

func TestDoSuccessReturnsNil(t *testing.T) {
	ctx := context.Background()

	fn := func(ctx context.Context) error {
		return nil
	}

	err := Do(ctx, fn, WithMaxAttempts(3))

	if err != nil {
		t.Errorf("Expected nil error on success, got: %v", err)
	}
}
