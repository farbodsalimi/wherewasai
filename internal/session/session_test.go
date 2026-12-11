package session

import (
	"testing"
	"time"
)

func TestSummary(t *testing.T) {
	longPrompt := "12345678901234567890123456789012345678901234567890123456789012345678901234567890extra"
	if got, want := Summary(longPrompt), longPrompt[:77]+"..."; got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
	if got := Summary(" \n\t "); got != "(no prompt)" {
		t.Fatalf("Summary() = %q, want %q", got, "(no prompt)")
	}
}

func TestNew(t *testing.T) {
	got := New("p", "id", time.Time{}, []string{" ", "a\n b", "c"})
	if got.Prompt != "a b" || len(got.Prompts) != 2 || got.Prompts[1] != "c" {
		t.Fatalf("New() = %+v", got)
	}
}
