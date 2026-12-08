package session

import "testing"

func TestSummary(t *testing.T) {
	longPrompt := "12345678901234567890123456789012345678901234567890123456789012345678901234567890extra"
	if got, want := Summary(longPrompt), longPrompt[:77]+"..."; got != want {
		t.Fatalf("Summary() = %q, want %q", got, want)
	}
	if got := Summary(" \n\t "); got != "(no prompt)" {
		t.Fatalf("Summary() = %q, want %q", got, "(no prompt)")
	}
}
