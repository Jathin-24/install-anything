package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

// releaseServer serves a fake GitHub API plus the asset files.
func releaseServer(t *testing.T, tag, assetName string, binary []byte, checksumLine string) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	var srv *httptest.Server
	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		rel := Release{Tag: tag, Assets: []Asset{
			{Name: assetName, URL: srv.URL + "/dl/bin"},
			{Name: "checksums.txt", URL: srv.URL + "/dl/sums"},
		}}
		json.NewEncoder(w).Encode(rel)
	})
	mux.HandleFunc("/dl/bin", func(w http.ResponseWriter, _ *http.Request) { w.Write(binary) })
	mux.HandleFunc("/dl/sums", func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, checksumLine) })
	srv = httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return srv
}

func newUpdater(t *testing.T, srv *httptest.Server, current string) (*Updater, string) {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "ia")
	if err := os.WriteFile(exe, []byte("OLD"), 0o755); err != nil {
		t.Fatal(err)
	}
	return &Updater{Repo: "o/r", APIBase: srv.URL, Current: current, GOOS: "linux", GOARCH: "amd64", Exe: exe, Client: srv.Client()}, exe
}

func TestUpdateReplacesBinaryWhenChecksumMatches(t *testing.T) {
	newBin := []byte("NEW-BINARY")
	srv := releaseServer(t, "v1.2.0", "ia_linux_amd64", newBin, sum(newBin)+"  ia_linux_amd64\n")
	u, exe := newUpdater(t, srv, "1.1.0")
	var out bytes.Buffer
	res, err := u.Update(context.Background(), false, false, &out)
	if err != nil || !res.Updated {
		t.Fatalf("res=%+v err=%v\n%s", res, err, out.String())
	}
	if got, _ := os.ReadFile(exe); string(got) != "NEW-BINARY" {
		t.Fatalf("binary not replaced: %q", got)
	}
	if info, _ := os.Stat(exe); info.Mode().Perm()&0o100 == 0 && os.PathSeparator == '/' {
		t.Fatal("new binary is not executable")
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".ia-update-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
}

func TestChecksumMismatchLeavesBinaryUntouched(t *testing.T) {
	srv := releaseServer(t, "v2.0.0", "ia_linux_amd64", []byte("EVIL"), strings.Repeat("0", 64)+"  ia_linux_amd64\n")
	u, exe := newUpdater(t, srv, "1.0.0")
	_, err := u.Update(context.Background(), false, false, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("want checksum error, got %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "OLD" {
		t.Fatalf("binary was modified: %q", got)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), ".ia-update-*"))
	if len(left) != 0 {
		t.Fatalf("temp files left behind: %v", left)
	}
}

func TestMissingChecksumEntryRefused(t *testing.T) {
	srv := releaseServer(t, "v2.0.0", "ia_linux_amd64", []byte("X"), sum([]byte("X"))+"  some_other_file\n")
	u, exe := newUpdater(t, srv, "1.0.0")
	if _, err := u.Update(context.Background(), false, false, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "no entry") {
		t.Fatalf("got %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "OLD" {
		t.Fatal("binary modified")
	}
}

func TestUpToDateAndCheckOnly(t *testing.T) {
	srv := releaseServer(t, "v1.0.0", "ia_linux_amd64", []byte("X"), "")
	u, _ := newUpdater(t, srv, "1.0.0")
	var out bytes.Buffer
	res, err := u.Update(context.Background(), false, false, &out)
	if err != nil || !res.UpToDate || !strings.Contains(out.String(), "up to date") {
		t.Fatalf("res=%+v err=%v out=%s", res, err, out.String())
	}
	srv2 := releaseServer(t, "v1.5.0", "ia_linux_amd64", []byte("X"), "")
	u2, exe := newUpdater(t, srv2, "1.0.0")
	out.Reset()
	res, err = u2.Update(context.Background(), true, false, &out)
	if err != nil || res.Updated || !strings.Contains(out.String(), "Update available: 1.0.0 -> v1.5.0") {
		t.Fatalf("res=%+v err=%v out=%s", res, err, out.String())
	}
	if got, _ := os.ReadFile(exe); string(got) != "OLD" {
		t.Fatal("--check must not modify the binary")
	}
}

func TestDevBuildNeedsForce(t *testing.T) {
	newBin := []byte("NEW")
	srv := releaseServer(t, "v1.0.0", "ia_linux_amd64", newBin, sum(newBin)+"  ia_linux_amd64\n")
	u, _ := newUpdater(t, srv, "dev")
	if _, err := u.Update(context.Background(), false, false, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "development build") {
		t.Fatalf("got %v", err)
	}
	if res, err := u.Update(context.Background(), false, true, &bytes.Buffer{}); err != nil || !res.Updated {
		t.Fatalf("force: %+v %v", res, err)
	}
}

func TestNoBuildForPlatform(t *testing.T) {
	srv := releaseServer(t, "v9.0.0", "ia_plan9_mips", []byte("X"), "")
	u, _ := newUpdater(t, srv, "1.0.0")
	if _, err := u.Update(context.Background(), false, false, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "no build for linux/amd64") {
		t.Fatalf("got %v", err)
	}
}

func TestNoReleases(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	u := &Updater{Repo: "o/r", APIBase: srv.URL, Current: "1.0.0", Client: srv.Client()}
	if _, err := u.Latest(context.Background()); err == nil || !strings.Contains(err.Error(), "no releases") {
		t.Fatalf("got %v", err)
	}
}

func TestCompareVersions(t *testing.T) {
	tests := []struct {
		a, b string
		want int
	}{
		{"1.2.3", "1.2.3", 0}, {"v1.2.3", "1.2.3", 0}, {"1.10.0", "1.9.9", 1}, {"1.0.0", "1.0.1", -1},
		{"2", "1.9", 1}, {"1.0", "1.0.0", 0}, {"v1.2.3-rc1", "1.2.3", 0}, {"0.1.0", "0.2.0", -1},
	}
	for _, tt := range tests {
		if got := CompareVersions(tt.a, tt.b); got != tt.want {
			t.Errorf("CompareVersions(%q,%q)=%d want %d", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestAssetNameAndChecksums(t *testing.T) {
	if AssetName("windows", "amd64") != "ia_windows_amd64.exe" || AssetName("darwin", "arm64") != "ia_darwin_arm64" {
		t.Fatal("bad asset names")
	}
	m := ParseChecksums("ABC123  ia_linux_amd64\ndef456 *ia_windows_amd64.exe\n\njunk\n")
	if m["ia_linux_amd64"] != "abc123" || m["ia_windows_amd64.exe"] != "def456" || len(m) != 2 {
		t.Fatalf("got %v", m)
	}
}
