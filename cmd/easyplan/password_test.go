package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestReadPassword checks every combination of the variables of the login.
func TestReadPassword(t *testing.T) {
	const good = "correct horse battery"
	file := filepath.Join(t.TempDir(), "password")
	if err := os.WriteFile(file, []byte(good+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := map[string]struct {
		auth, password, file string
		want, wantErr        string
	}{
		"nothing is set":        {wantErr: "no password is set"},
		"password":              {password: good, want: good},
		"password file":         {file: file, want: good},
		"spaces are kept":       {password: "  with spaces  ", want: "  with spaces  "},
		"umlauts count as one":  {password: "äöüäöüäöüäö", wantErr: "too short"},
		"too short":             {password: "elevenchars", wantErr: "too short"},
		"missing file":          {file: file + ".missing", wantErr: "cannot read the password"},
		"both sources":          {password: good, file: file, wantErr: "both set"},
		"switched off":          {auth: "off"},
		"off with a password":   {auth: "off", password: good, wantErr: "contradicts"},
		"on without a password": {auth: "on", wantErr: "no password is set"},
		"unknown value":         {auth: "false", wantErr: "want on or off"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Setenv("EASYPLAN_AUTH", tc.auth)
			t.Setenv("EASYPLAN_PASSWORD", tc.password)
			t.Setenv("EASYPLAN_PASSWORD_FILE", tc.file)

			got, err := readPassword()
			if tc.wantErr == "" && err != nil {
				t.Fatalf("readPassword() failed: %v", err)
			}
			if tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("the error is %v, want one with %q", err, tc.wantErr)
			}
			if got != tc.want {
				t.Errorf("the password is %q, want %q", got, tc.want)
			}
			if err != nil && tc.password != "" && strings.Contains(err.Error(), tc.password) {
				t.Errorf("the error shows the password: %v", err)
			}
		})
	}
}

// TestRun_does_not_start_without_a_password checks that a forgotten variable
// does not lead to an open application.
func TestRun_does_not_start_without_a_password(t *testing.T) {
	for _, name := range []string{"EASYPLAN_AUTH", "EASYPLAN_PASSWORD", "EASYPLAN_PASSWORD_FILE"} {
		t.Setenv(name, "")
	}
	data := t.TempDir()
	t.Setenv("EASYPLAN_DATA", data)
	if err := run(nil); err == nil || !strings.Contains(err.Error(), "no password is set") {
		t.Fatalf("run() returns %v, want an error about the password", err)
	}
	if names, _ := readDirNames(data); len(names) != 0 {
		t.Errorf("the program wrote %v before it checked the password", names)
	}
}
