package llm

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
)

// ErrorKind is where a model request failed.
type ErrorKind uint8

const (
	// ErrStatus is a reply with an HTTP status other than 2xx.
	ErrStatus ErrorKind = iota
	// ErrParse is a server event that is not JSON.
	ErrParse
	// ErrServer is an error event from the service.
	ErrServer
	// ErrRead is a failure reading the stream.
	ErrRead
	// ErrIdle is a stream that went silent for too long.
	ErrIdle
)

// Error is a failed model request, with what the interface needs to say it in its own language. Its Error method is the English form.
type Error struct {
	Kind ErrorKind
	// Status is the HTTP status, as "401 Unauthorized".
	Status string
	// StatusCode is the numeric HTTP status.
	StatusCode int
	// Body is what the service sent with a failed status.
	Body string
	// Message is what a service's error event said.
	Message string
	// Err is the underlying failure, for parse and read errors.
	Err error
	// Overflow marks a request the service refused because it is larger than the model's context window.
	Overflow bool
	// MediaLimit marks a request the service refused for too many or too large pictures.
	MediaLimit bool
	// RetryAfter is how long the service asked the client to wait before retrying.
	RetryAfter time.Duration
}

// Is reports the overflow and media limit sentinels for refused requests.
func (e *Error) Is(target error) bool {
	if e.Overflow && target == agent.ErrContextOverflow {
		return true
	}
	return e.MediaLimit && target == agent.ErrMediaLimit
}

// RetryHint says whether a failed request may be retried and how long to wait.
func (e *Error) RetryHint() agent.RetryHint {
	switch e.Kind {
	case ErrStatus:
		if retryableStatus(e.StatusCode) {
			return agent.RetryHint{Retryable: true, Timeout: e.StatusCode == http.StatusRequestTimeout, After: e.RetryAfter}
		}
	case ErrIdle:
		return agent.RetryHint{Retryable: true, Timeout: true}
	case ErrRead:
		var network net.Error
		timeout := errors.As(e.Err, &network) && network.Timeout()
		retryable := !errors.Is(e.Err, context.Canceled) && !errors.Is(e.Err, context.DeadlineExceeded)
		return agent.RetryHint{Retryable: retryable, Timeout: timeout}
	}
	return agent.RetryHint{}
}

// retryableStatus reports whether an HTTP status is a transient failure worth retrying.
func retryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout, 529:
		return true
	}
	return false
}

func (e *Error) Error() string {
	switch e.Kind {
	case ErrStatus:
		return fmt.Sprintf("model service returned %s: %s", e.Status, e.Body)
	case ErrParse:
		return fmt.Sprintf("could not parse the model reply: %v", e.Err)
	case ErrServer:
		return fmt.Sprintf("model service error: %s", e.Message)
	case ErrIdle:
		return fmt.Sprintf("the model stopped sending: %v", e.Err)
	default:
		return fmt.Sprintf("could not read the model reply: %v", e.Err)
	}
}

// parseRetryAfter reads a Retry-After header in seconds or HTTP-date form.
func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
}

// MessageError describes a failed request for a message's metadata.
func (e *Error) MessageError() agent.MessageError {
	kind := "error"
	switch e.Kind {
	case ErrStatus:
		kind = "status"
	case ErrParse:
		kind = "parse"
	case ErrServer:
		kind = "server"
	case ErrRead:
		kind = "read"
	case ErrIdle:
		kind = "idle"
	}
	message := e.Message
	if message == "" && e.Err != nil {
		message = e.Err.Error()
	}
	return agent.MessageError{Kind: kind, Status: e.Status, Body: e.Body, Message: message}
}
