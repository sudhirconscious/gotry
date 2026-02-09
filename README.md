# gotry

A lightweight retry library for Go with configurable backoff strategies and retry conditions.

## Features

- **Context-Aware**: Full support for `context.Context` cancellation and timeouts
- **Flexible Backoff**: Built-in fixed and exponential backoff strategies
- **Conditional Retry**: Customize which errors should trigger retries
- **Idiomatic Go**: Uses functional options pattern and standard library conventions

## Installation

```bash
go get gotry/retry
```

## Quick Start

```go
package main

import (
    "context"
    "errors"
    "fmt"
    "time"
    
    "gotry/retry"
)

func main() {
    ctx := context.Background()
    
    err := retry.Do(ctx, func(ctx context.Context) error {
        // Your operation here
        return doSomething()
    },
        retry.WithMaxAttempts(5),
        retry.WithBackoff(retry.Exponential(100*time.Millisecond)),
    )
    
    if err != nil {
        fmt.Printf("Operation failed: %v\n", err)
    }
}
```

## API Reference

### Core Function

```go
func Do(
    ctx context.Context,
    fn func(context.Context) error,
    opts ...Option,
) error
```

Executes the provided function with retry logic. Returns `nil` on success, or an error if all attempts are exhausted or the context is cancelled.

**Default behavior** (no options):
- Maximum 3 attempts
- No backoff delay
- Retry on all errors

### Options

#### `WithMaxAttempts(int)`

Sets the maximum number of attempts (including the initial attempt).

```go
retry.Do(ctx, fn, retry.WithMaxAttempts(5))
```

Values less than 1 default to 1.

#### `WithBackoff(Backoff)`

Sets the backoff strategy to use between retry attempts.

```go
// Fixed delay
retry.Do(ctx, fn, retry.WithBackoff(retry.Fixed(1*time.Second)))

// Exponential backoff
retry.Do(ctx, fn, retry.WithBackoff(retry.Exponential(100*time.Millisecond)))
```

#### `WithRetryIf(func(error) bool)`

Sets a predicate function to determine if an error should trigger a retry.

```go
retry.Do(ctx, fn, retry.WithRetryIf(func(err error) bool {
    // Only retry on temporary errors
    var tempErr *TemporaryError
    return errors.As(err, &tempErr)
}))
```

If the function returns `false`, the error is returned immediately without retrying.

### Backoff Strategies

#### `Fixed(duration time.Duration)`

Returns a backoff that always waits the same duration between attempts.

```go
backoff := retry.Fixed(500 * time.Millisecond)
```

#### `Exponential(base time.Duration)`

Returns a backoff that exponentially increases the delay: `base * 2^attempt`

```go
backoff := retry.Exponential(100 * time.Millisecond)
// Delays: 100ms, 200ms, 400ms, 800ms, ...
```

The exponential backoff is capped at 1 hour to prevent overflow.

### Custom Backoff

Implement the `Backoff` interface to create custom strategies:

```go
type Backoff interface {
    Next(attempt int) time.Duration
}
```

The `attempt` parameter is zero-based (0 for first retry, 1 for second, etc.).

## Error Handling

When all retry attempts are exhausted, `Do` returns an error that includes both:
- `ErrMaxAttemptsExceeded`: Sentinel error indicating retry exhaustion
- The last error from the function

Use `errors.Is()` and `errors.As()` to check for specific errors:

```go
err := retry.Do(ctx, fn, opts...)
if errors.Is(err, retry.ErrMaxAttemptsExceeded) {
    // All retries exhausted
}
if errors.Is(err, originalErr) {
    // Check for the original error
}
```

## Examples

### HTTP Client with Retry

```go
func fetchWithRetry(ctx context.Context, url string) ([]byte, error) {
    var body []byte
    
    err := retry.Do(ctx, func(ctx context.Context) error {
        req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
        if err != nil {
            return err
        }
        
        resp, err := http.DefaultClient.Do(req)
        if err != nil {
            return err
        }
        defer resp.Body.Close()
        
        // Retry on server errors (5xx)
        if resp.StatusCode >= 500 {
            return fmt.Errorf("server error: %d", resp.StatusCode)
        }
        
        // Don't retry on client errors (4xx)
        if resp.StatusCode >= 400 {
            return &NonRetryableError{StatusCode: resp.StatusCode}
        }
        
        body, err = io.ReadAll(resp.Body)
        return err
    },
        retry.WithMaxAttempts(5),
        retry.WithBackoff(retry.Exponential(100*time.Millisecond)),
        retry.WithRetryIf(func(err error) bool {
            var nre *NonRetryableError
            return !errors.As(err, &nre)
        }),
    )
    
    return body, err
}
```

### Database Connection with Timeout

```go
func connectDB(ctx context.Context, dsn string) (*sql.DB, error) {
    var db *sql.DB
    
    ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
    defer cancel()
    
    err := retry.Do(ctx, func(ctx context.Context) error {
        var err error
        db, err = sql.Open("postgres", dsn)
        if err != nil {
            return err
        }
        
        // Test connection
        return db.PingContext(ctx)
    },
        retry.WithMaxAttempts(10),
        retry.WithBackoff(retry.Exponential(500*time.Millisecond)),
    )
    
    return db, err
}
```

### Selective Retry Based on Error Type

```go
type TemporaryError struct {
    error
}

func processWithRetry(ctx context.Context, data []byte) error {
    return retry.Do(ctx, func(ctx context.Context) error {
        err := process(data)
        if err != nil {
            // Wrap temporary errors
            if isTemporary(err) {
                return &TemporaryError{err}
            }
            return err
        }
        return nil
    },
        retry.WithMaxAttempts(5),
        retry.WithBackoff(retry.Fixed(1*time.Second)),
        retry.WithRetryIf(func(err error) bool {
            var te *TemporaryError
            return errors.As(err, &te)
        }),
    )
}
```

## Testing

Run all tests:

```bash
go test ./retry/...
```

Run tests with coverage:

```bash
go test -cover ./retry/...
```

Run examples:

```bash
go run examples/http_example.go
```