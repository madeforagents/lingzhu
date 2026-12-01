package app

import (
	"time"

	"lingzhu/internal/components"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
)

// copyDelay is how long a copy control says it copied before returning to its glyph.
const copyDelay = 1400 * time.Millisecond

// copyText puts text on the clipboard and marks the control that copied it, which shows a check for a moment.
func (a *App) copyText(key, text string) {
	if text == "" {
		return
	}
	// The clipboard is the platform's, and dispatching to it needs a window to run on.
	if a.Win != nil {
		_ = mygo.Clipboard.Write(transfer.TextData(text))
	}
	a.view.copied, a.view.copiedToken = key, a.view.copiedToken+1
	token := a.view.copiedToken
	go func() {
		time.Sleep(copyDelay)
		a.update(func() {
			if a.view.copied != key || a.view.copiedToken != token {
				return
			}
			a.view.copied = ""
			if a.Win != nil && !a.closed {
				a.Win.Invalidate()
			}
		})
	}()
	if a.Win != nil {
		a.Win.Invalidate()
	}
}

// copier is the copy control for one piece of text, keyed so its check shows on that control alone.
func (a *App) copier(key, text string) components.CopyProps {
	return components.CopyProps{
		Label:  a.text.Copy(),
		Done:   a.text.Copied(),
		Copied: a.view.copied == key,
		Text:   text,
		OnCopy: func(text string) { a.copyText(key, text) },
	}
}

// copierOutput copies the full output kept under id, read when the control is pressed rather than every frame.
func (a *App) copierOutput(key, id string) components.CopyProps {
	props := a.copier(key, "")
	props.OnCopy = func(string) {
		if text := a.outputText(id); text != "" {
			a.copyText(key, text)
		}
	}
	return props
}
