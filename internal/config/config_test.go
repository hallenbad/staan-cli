package config

import (
	"testing"
)

func TestNewClientRejectsInvalidTimeout(t *testing.T) {
	t.Setenv("STAAN_API_KEY", "test-key")

	for _, val := range []string{"0s", "-5s", "not-a-duration"} {
		t.Run(val, func(t *testing.T) {
			t.Setenv("STAAN_TIMEOUT", val)
			if _, err := NewClient(); err == nil {
				t.Errorf("STAAN_TIMEOUT=%q should fail", val)
			}
		})
	}
}

func TestNewClientAcceptsPositiveTimeout(t *testing.T) {
	t.Setenv("STAAN_API_KEY", "test-key")
	t.Setenv("STAAN_TIMEOUT", "15s")
	if _, err := NewClient(); err != nil {
		t.Fatalf("NewClient returned error: %v", err)
	}
}
