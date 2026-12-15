package llm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// A failed request reports the status and what the service said.
func TestStreamError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, `{"error":{"message":"bad key"}}`)
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "bad").Stream(context.Background(), nil, nil)
	if err == nil {
		t.Fatal("no error for a 401")
	}
	if !strings.Contains(err.Error(), "401") || !strings.Contains(err.Error(), "bad key") {
		t.Errorf("error %q", err)
	}
}

// A failed request is a structured error, so a caller can say it in its own language.
func TestStreamErrorKind(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "bad key")
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "bad").Stream(context.Background(), nil, nil)
	var failure *Error
	if !errors.As(err, &failure) {
		t.Fatalf("error %v", err)
	}
	if failure.Kind != ErrStatus || failure.Status != "401 Unauthorized" || failure.Body != "bad key" {
		t.Errorf("failure %+v", failure)
	}
	if !strings.Contains(failure.Error(), "401 Unauthorized") {
		t.Errorf("english error %q", failure.Error())
	}
}

// A refusal for context length is reported as the overflow sentinel, so the agent can compact and retry.
func TestStreamContextOverflow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":{"code":"context_length_exceeded","message":"This model's maximum context length is 8192 tokens."}}`)
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "key").Stream(context.Background(), nil, nil)
	if !errors.Is(err, agent.ErrContextOverflow) {
		t.Fatalf("error %v", err)
	}
	var failure *Error
	if !errors.As(err, &failure) || !failure.Overflow {
		t.Errorf("failure %+v", failure)
	}
}

// Other failed statuses are not context overflows.
func TestStreamStatusIsNotOverflow(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		io.WriteString(w, "bad key")
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "test-model", "bad").Stream(context.Background(), nil, nil)
	if errors.Is(err, agent.ErrContextOverflow) {
		t.Errorf("error %v counts as overflow", err)
	}
}

// A stream that goes silent is ended by the idle timeout, with an error the interface can say, rather than waiting for the user to stop it.
func TestStreamIdleTimeout(t *testing.T) {
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		<-release
	}))
	defer srv.Close()
	defer close(release)

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.IdleTimeout = 100 * time.Millisecond
	ch, err := c.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.After(5 * time.Second)
	for {
		select {
		case chunk, ok := <-ch:
			if !ok {
				t.Fatal("the stream ended without a stall error")
			}
			if chunk.Err == nil {
				continue
			}
			var failure *Error
			if !errors.As(chunk.Err, &failure) || failure.Kind != ErrIdle {
				t.Fatalf("error %v", chunk.Err)
			}
			return
		case <-deadline:
			t.Fatal("a silent stream was never ended")
		}
	}
}

// A stream that keeps sending is not cut off by the idle timeout.
func TestStreamIdleTimeoutResets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		for range 5 {
			io.WriteString(w, `data: {"choices":[{"delta":{"content":"x"}}]}`+"\n\n")
			w.(http.Flusher).Flush()
			time.Sleep(40 * time.Millisecond)
		}
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()

	c := New(provider.Config{BaseURL: srv.URL}, "m", "")
	c.IdleTimeout = 150 * time.Millisecond
	ch, err := c.Stream(context.Background(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var text strings.Builder
	for chunk := range ch {
		if chunk.Err != nil {
			t.Fatalf("a live stream was cut off: %v", chunk.Err)
		}
		text.WriteString(chunk.Text)
	}
	if text.String() != "xxxxx" {
		t.Errorf("text %q", text.String())
	}
}

// A media refusal reports both the media and payload sentinels.
func TestStreamMediaLimit(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		io.WriteString(w, `{"error":{"message":"Request too large: too many images"}}`)
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "m", "key").Stream(context.Background(), nil, nil)
	if !errors.Is(err, agent.ErrMediaLimit) {
		t.Fatalf("error %v is not a media limit", err)
	}
	if !errors.Is(err, agent.ErrContextOverflow) {
		t.Errorf("error %v is not an overflow", err)
	}
	var failure *Error
	if !errors.As(err, &failure) || !failure.MediaLimit || failure.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("failure %+v", failure)
	}
}

// A rate limit reports its status and Retry-After delay for the retry policy.
func TestStreamRateLimitHint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "7")
		w.WriteHeader(http.StatusTooManyRequests)
		io.WriteString(w, "slow down")
	}))
	defer srv.Close()

	_, err := New(provider.Config{BaseURL: srv.URL}, "m", "key").Stream(context.Background(), nil, nil)
	var failure *Error
	if !errors.As(err, &failure) {
		t.Fatalf("error %v", err)
	}
	hint := failure.RetryHint()
	if failure.StatusCode != http.StatusTooManyRequests || failure.RetryAfter != 7*time.Second {
		t.Errorf("failure %+v", failure)
	}
	if !hint.Retryable || hint.After != 7*time.Second || hint.Timeout {
		t.Errorf("hint %+v", hint)
	}
}
