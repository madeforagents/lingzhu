package app

import (
	"errors"
	"testing"

	"lingzhu/internal/llm"
)

// A model failure reads in the interface's language, whatever its kind.
func TestModelError(t *testing.T) {
	a := New()
	cases := []struct {
		err  error
		want string
	}{
		{&llm.Error{Kind: llm.ErrStatus, Status: "401 Unauthorized", Body: "bad key"}, a.text.ModelStatus("401 Unauthorized", "bad key")},
		{&llm.Error{Kind: llm.ErrParse, Err: errors.New("bad json")}, a.text.ModelParse("bad json")},
		{&llm.Error{Kind: llm.ErrServer, Message: "rate limit"}, a.text.ModelServer("rate limit")},
		{&llm.Error{Kind: llm.ErrRead, Err: errors.New("reset")}, a.text.ModelRead("reset")},
		{&llm.Error{Kind: llm.ErrIdle, Err: errors.New("i/o timeout")}, a.text.ModelIdle()},
	}
	for _, c := range cases {
		if got := a.modelError(c.err); got != c.want {
			t.Errorf("%v says %q, want %q", c.err, got, c.want)
		}
	}
	if got := a.modelError(errors.New("plain")); got != "plain" {
		t.Errorf("a plain error says %q", got)
	}
}
