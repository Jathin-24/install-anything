package telemetry

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTelemetryDefaultsDisabledAndPersistsPreference(t *testing.T) {
	home := t.TempDir()
	enabled, err := Enabled(home)
	if err != nil || enabled {
		t.Fatalf("default preference = %v, %v; want false, nil", enabled, err)
	}
	if err := SetEnabled(home, true); err != nil {
		t.Fatal(err)
	}
	enabled, err = Enabled(home)
	if err != nil || !enabled {
		t.Fatalf("enabled preference = %v, %v; want true, nil", enabled, err)
	}
	if err := SetEnabled(home, false); err != nil {
		t.Fatal(err)
	}
	enabled, err = Enabled(home)
	if err != nil || enabled {
		t.Fatalf("disabled preference = %v, %v; want false, nil", enabled, err)
	}
}

func TestSendReportsOnlyMinimalInstallMetadata(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/telemetry" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode event: %v", err)
		}
		if len(payload) != 4 {
			t.Errorf("event fields = %v, want exactly four", payload)
		}
		for _, key := range []string{"event_id", "cli_version", "os", "arch"} {
			if payload[key] == nil {
				t.Errorf("event missing %q: %v", key, payload)
			}
		}
		for _, key := range []string{"tool", "email", "ip", "scan", "command"} {
			if _, exists := payload[key]; exists {
				t.Errorf("event unexpectedly contains %q", key)
			}
		}
		w.WriteHeader(http.StatusAccepted)
	}))
	defer server.Close()

	if err := Send(context.Background(), server.URL+"/api/telemetry", "1.2.3", "windows", "amd64"); err != nil {
		t.Fatal(err)
	}
}

func TestSendRejectsInsecureOrUnexpectedEndpoints(t *testing.T) {
	for _, endpoint := range []string{
		"http://example.com/api/telemetry",
		"https://example.com/other",
		"https://user:pass@example.com/api/telemetry",
		"https://example.com/api/telemetry?debug=true",
	} {
		if err := Send(context.Background(), endpoint, "1", "linux", "amd64"); err == nil {
			t.Errorf("Send(%q) succeeded; want endpoint validation error", endpoint)
		}
	}
}

func TestEnabledReportsCorruptPreferences(t *testing.T) {
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "telemetry.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Enabled(home); err == nil || !strings.Contains(err.Error(), "corrupt") {
		t.Fatalf("Enabled error = %v, want corrupt-settings error", err)
	}
}
