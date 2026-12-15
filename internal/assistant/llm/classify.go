package llm

import (
	"net/http"
	"strings"
)

// contextOverflow reports a failed status that refused the request for exceeding the context window or payload size.
func contextOverflow(status int, body string) bool {
	if status != http.StatusBadRequest && status != http.StatusRequestEntityTooLarge && status != http.StatusUnprocessableEntity {
		return false
	}
	if status == http.StatusRequestEntityTooLarge {
		return true
	}
	return contextOverflowText(body) || payloadTooLargeText(body)
}

// contextOverflowText recognizes the messages providers use for a request longer than the context window.
func contextOverflowText(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"context_length_exceeded",
		"maximum context length",
		"context window",
		"prompt is too long",
		"input is too long",
		"too many tokens in",
		"exceeds the maximum number of tokens",
		"reduce the length of the messages",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// mediaLimit reports a failed status caused by too many or too large inline pictures.
func mediaLimit(status int, body string) bool {
	if status != http.StatusBadRequest && status != http.StatusRequestEntityTooLarge && status != http.StatusUnprocessableEntity {
		return false
	}
	if status == http.StatusRequestEntityTooLarge {
		return true
	}
	return mediaLimitText(body)
}

// mediaLimitText recognizes provider refusals for too many or too large media attachments.
func mediaLimitText(text string) bool {
	return payloadTooLargeText(text) || mediaCountLimitText(text)
}

// payloadTooLargeText recognizes provider refusals for an oversized request payload.
func payloadTooLargeText(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"payload too large",
		"request body is too large",
		"request body too large",
		"request too large",
		"request entity too large",
		"content too large",
		"body too large",
		"exceeds the maximum size",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// mediaCountLimitText recognizes provider refusals for too many or too large pictures.
func mediaCountLimitText(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"too many images",
		"too many image",
		"too many attachments",
		"maximum number of images",
		"max images",
		"image limit",
		"media_limit",
		"media limit",
		"too many media",
		"number of images",
		"image is too large",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}
