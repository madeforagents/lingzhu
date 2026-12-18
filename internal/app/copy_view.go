package app

import (
	"time"

	"lingzhu/internal/ui/components"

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
	time.AfterFunc(copyDelay, func() {
		a.postEvent(copyDoneEvent{key: key, token: token})
	})
	a.touchScopes(scopeCopy)
}

// applyCopyDone clears a copy check mark on the UI thread when it is still the latest.
func (a *App) applyCopyDone(key string, token uint64) {
	if a.view.copied != key || a.view.copiedToken != token {
		return
	}
	a.view.copied = ""
}

// copier is the copy control for one piece of text, keyed so its check shows on that control alone.
func (a *App) copier(key, text string) components.CopyProps {
	return a.copierFunc(key, func() string { return text })
}

// copierFunc is the copy control for text read when it is copied, as a reply still streaming.
func (a *App) copierFunc(key string, text func() string) components.CopyProps {
	return components.CopyProps{
		Label:  a.text.Copy(),
		Done:   a.text.Copied(),
		Copied: func() bool { a.view.copyRev.Get(); return a.view.copied == key },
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
