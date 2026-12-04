package main

import (
	"strings"
	"testing"
)

func TestRunRejectsInvalidCommands(t *testing.T) {
	t.Setenv("HERDR_SOCKET_PATH", "/tmp/unused-herdr-title-test.sock")
	t.Setenv("HERDR_PLUGIN_CONTEXT_JSON", "{invalid")
	tests := []struct {
		args []string
		want string
	}{
		{nil, "usage"},
		{[]string{"unknown"}, "unknown command"},
		{[]string{"update", "extra"}, "usage"},
		{[]string{"refresh", "extra"}, "usage"},
		{[]string{"watch"}, "usage"},
		{[]string{"watch", "0"}, "invalid shell PID"},
		{[]string{"watch", "not-a-pid"}, "invalid shell PID"},
		{[]string{"new-tab", "extra"}, "unexpected action arguments"},
		{[]string{"new-tab"}, "invalid plugin action context"},
		{[]string{"close-pane"}, "invalid plugin action context"},
	}
	for _, tt := range tests {
		err := run(tt.args)
		if err == nil || !strings.Contains(err.Error(), tt.want) {
			t.Errorf("run(%q): got %v, want %q", tt.args, err, tt.want)
		}
	}
}

func TestRunRequiresSocket(t *testing.T) {
	t.Setenv("HERDR_SOCKET_PATH", "")
	if err := run([]string{"refresh"}); err == nil || !strings.Contains(err.Error(), "HERDR_SOCKET_PATH") {
		t.Fatalf("missing socket: %v", err)
	}
}
