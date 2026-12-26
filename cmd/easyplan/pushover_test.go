package main

import (
	"strings"
	"testing"
)

// TestReadPushover checks that the reminders need both keys or none.
func TestReadPushover(t *testing.T) {
	for _, tc := range []struct {
		token, user      string
		enabled, wantErr bool
	}{
		{"", "", false, false},
		{"app-key", "user-key", true, false},
		{"app-key", "", false, true},
		{"", "user-key", false, true},
	} {
		t.Setenv("EASYPLAN_PUSHOVER_TOKEN", tc.token)
		t.Setenv("EASYPLAN_PUSHOVER_USER", tc.user)
		got, err := readPushover()
		if (got != nil) != tc.enabled || (err != nil) != tc.wantErr {
			t.Errorf("readPushover() with %q and %q = %v, %v", tc.token, tc.user, got, err)
		}
		if err != nil && strings.Contains(err.Error(), "-key") {
			t.Errorf("the error shows a key: %v", err)
		}
	}
}
