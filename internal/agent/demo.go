package agent

import (
	"context"
	"math/rand/v2"
	"time"
)

// Demo is the model the app uses until it is configured: it streams a fixed
// reply that shows what the conversation view can render. Reply is the text
// it streams, so the app can say it in its language; empty uses the
// built-in demo.
type Demo struct{ Reply string }

// text is the reply this demo streams.
func (d Demo) text() string {
	if d.Reply != "" {
		return d.Reply
	}
	return demoReply
}

// Stream streams the demo reply in chunks.
func (d Demo) Stream(ctx context.Context, messages []Message, tools []ToolDef) (<-chan Chunk, error) {
	text := d.text()
	ch := make(chan Chunk)
	go func() {
		defer close(ch)
		for i := 0; i < len(text); {
			n := min(len(text)-i, 2+rand.IntN(6))
			for n < len(text)-i && text[i+n]&0xC0 == 0x80 {
				n++
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(time.Duration(8+rand.IntN(24)) * time.Millisecond):
			}
			select {
			case <-ctx.Done():
				return
			case ch <- Chunk{Text: text[i : i+n]}:
			}
			i += n
		}
	}()
	return ch, nil
}

// demoReply stands in for the model until the app talks to one. The app
// passes its own localized reply; this is the fallback for direct use.
const demoReply = "### Local demo\n\n" +
	"No model is connected, so this reply is generated locally.\n\n" +
	"- Create and switch conversations on the left\n" +
	"- The message list follows the latest reply\n" +
	"- Replies render **Markdown**, code blocks and tables\n"
