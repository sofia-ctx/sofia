package main

import (
	"os"
	"testing"
)

func TestAgentFooterDefault(t *testing.T) {
	for _, tt := range []struct{ source, pref, want string }{
		{"agent", "", "off"}, {"agent", "on", "on"}, {"manual", "", ""}, {"manual", "off", "off"},
	} {
		t.Setenv("SOFIA_SOURCE", tt.source)
		t.Setenv("SOFIA_FOOTER", tt.pref)
		t.Setenv("CODEX_THREAD_ID", "thread")
		agentFooterDefault()
		if got := os.Getenv("SOFIA_FOOTER"); got != tt.want {
			t.Errorf("source %q, pref %q: got %q", tt.source, tt.pref, got)
		}
	}
}
