package main

import (
	"strings"
	"testing"
)

func TestExecutionSecret(t *testing.T) {
	tests := []struct {
		name      string
		allowSeed string
		password  string
		want      string
		wantError string
	}{
		{name: "opt-in absent", password: "local secret", wantError: allowSeedEnvironment},
		{name: "opt-in differs", allowSeed: "true", password: "local secret", wantError: allowSeedEnvironment},
		{name: "password absent", allowSeed: "1", wantError: passwordEnvironment},
		{name: "accepted", allowSeed: "1", password: "local secret", want: "local secret"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := executionSecret(test.allowSeed, test.password)
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("executionSecret() error = %v, want reference to %s", err, test.wantError)
				}
				return
			}
			if err != nil || got != test.want {
				t.Fatalf("executionSecret() = (%q, %v), want accepted secret", got, err)
			}
		})
	}
}
