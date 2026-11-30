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

	"lingzhu/internal/provider"
)

// A stream that goes silent is ended by the idle timeout, with an error the
// interface can say, rather than waiting for the user to stop it.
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
		for i := 0; i < 5; i++ {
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
