package telemetry

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"
)

type settings struct {
	Schema  int  `json:"schema"`
	Enabled bool `json:"enabled"`
}

type installEvent struct {
	EventID    string `json:"event_id"`
	CLIVersion string `json:"cli_version"`
	OS         string `json:"os"`
	Arch       string `json:"arch"`
}

// Enabled reports whether this user explicitly opted in to install telemetry.
func Enabled(home string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(home, "telemetry.json"))
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var value settings
	if err := json.Unmarshal(data, &value); err != nil {
		return false, fmt.Errorf("telemetry settings are corrupt: %w", err)
	}
	if value.Schema != 1 {
		return false, fmt.Errorf("unsupported telemetry settings schema %d", value.Schema)
	}
	return value.Enabled, nil
}

// SetEnabled stores the user's telemetry preference in their ia config folder.
func SetEnabled(home string, enabled bool) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(settings{Schema: 1, Enabled: enabled}, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(home, ".telemetry-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(append(data, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(home, "telemetry.json"))
}

// Send reports a successful install without transmitting tool names, versions,
// user identifiers, environment scans, or command output.
func Send(ctx context.Context, endpoint, cliVersion, goos, goarch string) error {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		u.Path != "/api/telemetry" || (u.Scheme != "https" && !(u.Scheme == "http" && isLocalHost(u.Hostname()))) {
		return errors.New("telemetry endpoint must be HTTPS and end in /api/telemetry")
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return fmt.Errorf("create telemetry event id: %w", err)
	}
	payload, err := json.Marshal(installEvent{
		EventID: hex.EncodeToString(id[:]), CLIVersion: cliVersion, OS: goos, Arch: goarch,
	})
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("send telemetry event: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("telemetry endpoint returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func isLocalHost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}
