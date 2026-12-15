package agent

import (
	"slices"
	"strings"
)

const (
	defaultMediaImages  = 10
	defaultMediaBytes   = 16 << 20
	maxMediaRetries     = 8
	mediaOmittedMessage = "[earlier image omitted]"
)

// MediaBudget bounds the inline pictures one model request carries; zero fields use the defaults.
type MediaBudget struct {
	Images int
	Bytes  int
}

// effectiveMediaBudget applies any provider-refusal caps learned for conv to base.
func (conv *Conversation) effectiveMediaBudget(base MediaBudget) MediaBudget {
	if base.Images <= 0 {
		base.Images = defaultMediaImages
	}
	if base.Bytes <= 0 {
		base.Bytes = defaultMediaBytes
	}
	if conv.mediaCapped {
		base.Images = min(base.Images, conv.mediaImages)
		base.Bytes = min(base.Bytes, conv.mediaBytes)
	}
	return base
}

// tightenMediaBudget lowers conv's media cap after a refusal, reporting whether it changed.
func (conv *Conversation) tightenMediaBudget(base MediaBudget, messages []Message) bool {
	if historyImageCount(messages) == 0 {
		return false
	}
	current := conv.effectiveMediaBudget(base)
	next := current
	switch {
	case current.Images > 1:
		next.Images = max(1, current.Images/2)
		next.Bytes = max(1, current.Bytes/2)
	case current.Images > 0, current.Bytes > 0:
		next = MediaBudget{}
	default:
		return false
	}
	if next == current {
		return false
	}
	conv.mediaCapped = true
	conv.mediaImages = next.Images
	conv.mediaBytes = next.Bytes
	return true
}

// clearMediaCap forgets learned media caps after compaction shrinks the conversation.
func (conv *Conversation) clearMediaCap() {
	conv.mediaCapped = false
	conv.mediaImages = 0
	conv.mediaBytes = 0
}

// historyImageCount counts the inline pictures in a request history.
func historyImageCount(messages []Message) int {
	total := 0
	for i := range messages {
		message := &messages[i]
		total += len(message.Images)
		for j := range message.Parts {
			if message.Parts[j].Type == PartImage && message.Parts[j].Image != "" {
				total++
			}
		}
	}
	return total
}

// trimHistoryMedia drops the oldest inline pictures beyond budget in a request copy, never mutating the stored conversation.
func trimHistoryMedia(messages []Message, budget MediaBudget) []Message {
	keptImages, keptBytes := 0, 0
	keep := func(size int) bool {
		if budget.Images <= 0 || budget.Bytes <= 0 {
			return false
		}
		if keptImages >= budget.Images || keptBytes+size > budget.Bytes {
			return false
		}
		keptImages++
		keptBytes += size
		return true
	}
	for i := range slices.Backward(messages) {
		message := &messages[i]
		omitted := false
		if len(message.Images) > 0 {
			var kept []string
			for _, image := range slices.Backward(message.Images) {
				if keep(len(image)) {
					kept = append(kept, image)
					continue
				}
				omitted = true
			}
			if omitted {
				slices.Reverse(kept)
				message.Images = kept
			}
		}
		var imageParts []int
		for j := range message.Parts {
			if message.Parts[j].Type == PartImage && message.Parts[j].Image != "" {
				imageParts = append(imageParts, j)
			}
		}
		var copiedParts bool
		for _, j := range slices.Backward(imageParts) {
			if keep(len(message.Parts[j].Image)) {
				continue
			}
			if !copiedParts {
				message.Parts = append([]Part(nil), message.Parts...)
				copiedParts = true
			}
			message.Parts[j].Image = ""
			omitted = true
		}
		if omitted {
			if strings.TrimSpace(message.Text) == "" {
				message.Text = mediaOmittedMessage
			} else {
				message.Text += "\n" + mediaOmittedMessage
			}
		}
	}
	return messages
}
