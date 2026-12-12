// Package selfupdate upgrades the ia binary itself from GitHub Releases,
// refusing to install anything whose SHA-256 does not match checksums.txt.
package selfupdate

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const maxBinarySize = 200 << 20 // 200 MiB

// Asset is one downloadable file of a release.
type Asset struct {
	Name string `json:"name"`
	URL  string `json:"browser_download_url"`
}

// Release is the subset of the GitHub release API that ia needs.
type Release struct {
	Tag    string  `json:"tag_name"`
	Assets []Asset `json:"assets"`
}

// Updater performs the upgrade. Every field can be replaced in tests.
type Updater struct {
	Repo    string // "owner/name"
	APIBase string // default https://api.github.com (env IA_API_BASE overrides)
	Current string // running version, "dev" for local builds
	GOOS    string
	GOARCH  string
	Exe     string // path of the binary to replace
	Client  *http.Client
}

// New returns an Updater for the running binary.
func New(repo, current string) (*Updater, error) {
	exe, err := os.Executable()
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	base := os.Getenv("IA_API_BASE")
	if base == "" {
		base = "https://api.github.com"
	}
	return &Updater{
		Repo: repo, APIBase: strings.TrimRight(base, "/"), Current: current,
		GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Exe: exe,
		Client: &http.Client{Timeout: 5 * time.Minute},
	}, nil
}

// AssetName is the release file name for a platform, e.g. ia_linux_amd64.
func AssetName(goos, goarch string) string {
	n := fmt.Sprintf("ia_%s_%s", goos, goarch)
	if goos == "windows" {
		n += ".exe"
	}
	return n
}

// Latest asks GitHub for the newest release.
func (u *Updater) Latest(ctx context.Context) (*Release, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", u.APIBase, u.Repo)
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ia-selfupdate")
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("could not reach GitHub: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("no releases found for %s yet", u.Repo)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub answered %s", resp.Status)
	}
	var rel Release
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&rel); err != nil {
		return nil, fmt.Errorf("unreadable release data: %w", err)
	}
	if rel.Tag == "" {
		return nil, errors.New("release has no tag")
	}
	return &rel, nil
}

// Result describes what Update did.
type Result struct {
	Latest   string
	Updated  bool
	UpToDate bool
}

// Update checks for a newer release and, unless checkOnly, installs it.
func (u *Updater) Update(ctx context.Context, checkOnly, force bool, out io.Writer) (Result, error) {
	rel, err := u.Latest(ctx)
	if err != nil {
		return Result{}, err
	}
	res := Result{Latest: rel.Tag}
	if u.Current == "dev" && !force {
		return res, fmt.Errorf("this is a development build; latest release is %s (use --force to replace it anyway)", rel.Tag)
	}
	if !force && CompareVersions(rel.Tag, u.Current) <= 0 {
		res.UpToDate = true
		fmt.Fprintf(out, "ia is up to date (%s)\n", u.Current)
		return res, nil
	}
	if checkOnly {
		fmt.Fprintf(out, "Update available: %s -> %s (run: ia upgrade --self)\n", u.Current, rel.Tag)
		return res, nil
	}
	want := AssetName(u.GOOS, u.GOARCH)
	var bin, sums *Asset
	for i := range rel.Assets {
		switch rel.Assets[i].Name {
		case want:
			bin = &rel.Assets[i]
		case "checksums.txt":
			sums = &rel.Assets[i]
		}
	}
	if bin == nil {
		return res, fmt.Errorf("release %s has no build for %s/%s", rel.Tag, u.GOOS, u.GOARCH)
	}
	if sums == nil {
		return res, fmt.Errorf("release %s has no checksums.txt; refusing to install an unverified binary", rel.Tag)
	}
	sumText, err := u.fetchText(ctx, sums.URL)
	if err != nil {
		return res, err
	}
	expected, ok := ParseChecksums(sumText)[want]
	if !ok {
		return res, fmt.Errorf("checksums.txt has no entry for %s; refusing to install", want)
	}
	fmt.Fprintf(out, "Downloading %s %s ...\n", want, rel.Tag)
	tmp, err := u.download(ctx, bin.URL, expected)
	if err != nil {
		return res, err
	}
	defer os.Remove(tmp)
	if err := replaceBinary(u.Exe, tmp); err != nil {
		if os.IsPermission(err) {
			return res, fmt.Errorf("no permission to replace %s (re-run with sudo, or reinstall ia into a folder you own): %w", u.Exe, err)
		}
		return res, err
	}
	res.Updated = true
	fmt.Fprintf(out, "ia updated: %s -> %s\n", u.Current, rel.Tag)
	return res, nil
}

func (u *Updater) fetchText(ctx context.Context, url string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "ia-selfupdate")
	resp, err := u.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download of checksums failed: %s", resp.Status)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	return string(b), err
}

// download saves url next to the running binary and verifies its SHA-256.
func (u *Updater) download(ctx context.Context, url, expectedHex string) (string, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	req.Header.Set("User-Agent", "ia-selfupdate")
	resp, err := u.Client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download failed: %s", resp.Status)
	}
	tmp, err := os.CreateTemp(filepath.Dir(u.Exe), ".ia-update-*")
	if err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(resp.Body, maxBinarySize+1))
	cerr := tmp.Close()
	if err == nil {
		err = cerr
	}
	if err == nil && n > maxBinarySize {
		err = errors.New("download is unexpectedly large")
	}
	if err == nil && !strings.EqualFold(hex.EncodeToString(h.Sum(nil)), expectedHex) {
		err = errors.New("checksum mismatch: the download is corrupt or has been tampered with; nothing was installed")
	}
	if err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		os.Remove(tmp.Name())
		return "", err
	}
	return tmp.Name(), nil
}

// replaceBinary swaps the new file in. On Windows a running .exe cannot be
// overwritten but it can be renamed, so the old one is moved aside first.
func replaceBinary(exe, newFile string) error {
	if err := os.Rename(newFile, exe); err == nil {
		return nil
	}
	old := exe + ".old"
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		return err
	}
	if err := os.Rename(newFile, exe); err != nil {
		os.Rename(old, exe) // roll back
		return err
	}
	os.Remove(old) // may fail on Windows while running; harmless
	return nil
}

// ParseChecksums reads `sha256sum` style output into name -> hex.
func ParseChecksums(text string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		f := strings.Fields(line)
		if len(f) == 2 {
			m[strings.TrimPrefix(f[1], "*")] = strings.ToLower(f[0])
		}
	}
	return m
}

// CompareVersions compares dotted versions ("v1.2.3" == "1.2.3"). It returns
// -1, 0 or 1. Non-numeric parts compare as 0.
func CompareVersions(a, b string) int {
	pa, pb := parts(a), parts(b)
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

func parts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	v, _, _ = strings.Cut(v, "-")
	v, _, _ = strings.Cut(v, "+")
	var out []int
	for _, s := range strings.Split(v, ".") {
		n, _ := strconv.Atoi(s)
		out = append(out, n)
	}
	return out
}
