package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/sudhirconscious/gotry/retry"
)

// http client
type HTTPClient struct {
	client *http.Client
}

// create new client with  timeout.
func NewHTTPClient(timeout time.Duration) *HTTPClient {
	return &HTTPClient{
		client: &http.Client{
			Timeout: timeout,
		},
	}
}

// does GET request with retry logic for transient errors.
func (c *HTTPClient) Get(ctx context.Context, url string) ([]byte, error) {
	var body []byte

	err := retry.Do(ctx, func(ctx context.Context) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return err // Don't retry request creation errors
		}

		resp, err := c.client.Do(req)
		if err != nil {
			return fmt.Errorf("http request failed: %w", err)
		}
		defer resp.Body.Close()

		// Read response body
		data, err := io.ReadAll(resp.Body)
		if err != nil {
			return fmt.Errorf("failed to read response: %w", err)
		}

		// Check status code
		if resp.StatusCode >= 500 {
			// Server errors are retryable
			return fmt.Errorf("server error: status %d", resp.StatusCode)
		}

		if resp.StatusCode >= 400 {
			// Client errors are not retryable
			return &NonRetryableError{
				StatusCode: resp.StatusCode,
				Message:    string(data),
			}
		}

		body = data
		return nil
	},
		retry.WithMaxAttempts(5),
		retry.WithBackoff(retry.Exponential(100*time.Millisecond)),
		retry.WithRetryIf(func(err error) bool {
			// Don't retry client errors (4xx)
			var nonRetryable *NonRetryableError
			if errors.As(err, &nonRetryable) {
				return false
			}
			return true
		}),
	)

	return body, err
}

// represents an HTTP error that should not be retried.
type NonRetryableError struct {
	StatusCode int
	Message    string
}

func (e *NonRetryableError) Error() string {
	return fmt.Sprintf("non-retryable HTTP error: status %d: %s", e.StatusCode, e.Message)
}

type TemporaryError struct {
	msg string
}

func (e *TemporaryError) Error() string {
	return e.msg
}

func main() {
	// Example 1: Successful request with retries on transient failures
	fmt.Println("Example 1: HTTP GET with retry on server errors")
	fmt.Println("================================================")

	client := NewHTTPClient(10 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// This will retry on server errors (5xx) but not on client errors (4xx)
	body, err := client.Get(ctx, "https://httpbin.org/status/200")
	if err != nil {
		fmt.Printf("Request failed: %v\n", err)
	} else {
		fmt.Printf("Success! Response length: %d bytes\n", len(body))
	}

	fmt.Println()

	// Example 2: Simulating retries with exponential backoff
	fmt.Println("Example 2: Custom retry logic with exponential backoff")
	fmt.Println("========================================================")

	attempt := 0
	startTime := time.Now()

	err = retry.Do(
		context.Background(),
		func(ctx context.Context) error {
			attempt++
			elapsed := time.Since(startTime)
			fmt.Printf("Attempt %d (elapsed: %v)\n", attempt, elapsed.Round(time.Millisecond))

			// Simulate transient failures for first 3 attempts
			if attempt < 4 {
				return errors.New("transient error")
			}
			return nil
		},
		retry.WithMaxAttempts(5),
		retry.WithBackoff(retry.Exponential(100*time.Millisecond)),
	)

	if err != nil {
		fmt.Printf("Failed after %d attempts: %v\n", attempt, err)
	} else {
		fmt.Printf("Succeeded on attempt %d\n", attempt)
	}

	fmt.Println()

	// Example 3: Using RetryIf to control retry behavior
	fmt.Println("Example 3: Selective retry with RetryIf")
	fmt.Println("========================================")

	tempErr := &TemporaryError{msg: "temporary failure"}

	attempt = 0
	err = retry.Do(
		context.Background(),
		func(ctx context.Context) error {
			attempt++
			fmt.Printf("Attempt %d\n", attempt)

			if attempt == 1 {
				// First attempt: temporary error (will retry)
				return tempErr
			} else if attempt == 2 {
				// Second attempt: permanent error (won't retry)
				return errors.New("permanent error")
			}
			return nil
		},
		retry.WithMaxAttempts(5),
		retry.WithBackoff(retry.Fixed(50*time.Millisecond)),
		retry.WithRetryIf(func(err error) bool {
			// Only retry TemporaryError
			var te *TemporaryError
			return errors.As(err, &te)
		}),
	)

	if err != nil {
		fmt.Printf("Stopped after %d attempts: %v\n", attempt, err)
	}

	fmt.Println()

	// Example 4: Context cancellation
	fmt.Println("Example 4: Context cancellation during retry")
	fmt.Println("============================================")

	ctx2, cancel2 := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel2()

	attempt = 0
	startTime = time.Now()

	err = retry.Do(
		ctx2,
		func(ctx context.Context) error {
			attempt++
			elapsed := time.Since(startTime)
			fmt.Printf("Attempt %d (elapsed: %v)\n", attempt, elapsed.Round(time.Millisecond))
			return errors.New("will keep failing")
		},
		retry.WithMaxAttempts(10),
		retry.WithBackoff(retry.Fixed(100*time.Millisecond)),
	)

	if err != nil {
		fmt.Printf("Cancelled after %d attempts: %v\n", attempt, err)
	}

	fmt.Println()

	// Example 5: Fixed backoff
	fmt.Println("Example 5: Fixed backoff strategy")
	fmt.Println("===================================")

	attempt = 0
	startTime = time.Now()

	err = retry.Do(
		context.Background(),
		func(ctx context.Context) error {
			attempt++
			elapsed := time.Since(startTime)
			fmt.Printf("Attempt %d (elapsed: %v)\n", attempt, elapsed.Round(time.Millisecond))

			if attempt < 3 {
				return errors.New("temporary error")
			}
			return nil
		},
		retry.WithMaxAttempts(5),
		retry.WithBackoff(retry.Fixed(200*time.Millisecond)),
	)

	if err != nil {
		fmt.Printf("Failed: %v\n", err)
	} else {
		fmt.Printf("Succeeded after %d attempts\n", attempt)
	}
}
