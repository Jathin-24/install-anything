package cli

import (
	"context"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/Jathin-24/install-anything/internal/preset"
	"github.com/Jathin-24/install-anything/internal/scanner"
	"github.com/Jathin-24/install-anything/internal/state"
)

const usageStatus = "ia status [--json] [--adopt]"

func init() {
	register("status", "Show installed / not installed for every preset (ia status)", cmdStatus)
}

// statusRow is one line of the status report.
type statusRow struct {
	Name      string `json:"name"`
	Env       string `json:"env"`    // host | wsl | docker
	Status    string `json:"status"` // installed | broken probe | installed but not on PATH yet | not installed
	Version   string `json:"version,omitempty"`
	Manager   string `json:"manager,omitempty"`
	Tracked   bool   `json:"tracked"`
	OnPath    bool   `json:"on_path"`
	DetectVia string `json:"detect_via,omitempty"`
	// PackageVersion is the version the package manager reports for its
	// package. It is shown only as extra JSON detail; the table shows the
	// tool's own version from its probe command.
	PackageVersion string `json:"package_version,omitempty"`
	// InWSL and InDocker say whether the tool is also installed there. They
	// are JSON-only detail so the table stays readable.
	InWSL    bool `json:"in_wsl,omitempty"`
	InDocker bool `json:"in_docker,omitempty"`
}

// buildStatusRow merges one detection with the tracked state into a row.
// The probe version always wins for display; a manager version is only a
// fallback label for JSON, never the tool version.
func buildStatusRow(p *preset.Preset, d scanner.Detection, info scanner.Info, entry state.Entry, tracked bool) statusRow {
	detectedEnv := d.Env
	if detectedEnv == "" {
		detectedEnv = "host"
	}
	row := statusRow{Name: p.Name, Env: detectedEnv, Tracked: tracked, OnPath: d.OnPath, DetectVia: d.Via, PackageVersion: d.ManagerVersion}

	version := d.Version
	if version == "" && tracked {
		version = entry.Version
	}
	manager := d.Manager
	if manager == "" {
		manager = managerFor(p, info)
	}
	if tracked && entry.Manager != "" {
		manager = entry.Manager
	}

	switch {
	case d.OnPath:
		row.Status = "installed"
		row.Version = version // the tool's own version, straight from its probe
		row.Manager = orDash(manager)
	case d.ProbeFailed && d.Installed:
		// A binary is on PATH but its version command fails, and a manager
		// confirms the package. Do not print a fake version number.
		row.Status = "broken probe"
		row.Version = ""
		row.Manager = orDash(manager)
	case d.Installed:
		row.Status = "installed but not on PATH yet"
		row.Version = version
		row.Manager = orDash(manager)
	default:
		row.Status = "not installed"
		row.Version = ""
		row.Manager = ""
	}
	return row
}

func cmdStatus(ctx context.Context, a *App, args []string) error {
	fs := newFlagSet("status")
	var asJSON, adopt bool
	fs.BoolVar(&asJSON, "json", false, "")
	fs.BoolVar(&adopt, "adopt", false, "")
	if _, err := parse(fs, args, usageStatus); err != nil {
		return err
	}

	// --adopt writes state, so it takes the lock. Plain status never does.
	if adopt {
		release, err := a.acquireLock()
		if err != nil {
			return err
		}
		defer release()
	}
	reg, err := a.registry(nil)
	if err != nil {
		return err
	}
	info := a.Scanner.Scan(ctx)
	st := a.store()

	var rows []statusRow
	untracked := 0
	for _, p := range reg.All() {
		d := a.detectFull(ctx, p, info)
		// Tracked means on this PC (host). A WSL or Docker record alone
		// does not claim the host copy.
		entry, tracked := st.GetEnv(p.Name, "")
		if !tracked {
			// Old files may hold a wsl/docker record under the plain key.
			if e, ok := st.GetEnv(p.Name, "wsl"); ok {
				entry, tracked = e, false
			} else if e, ok := st.GetEnv(p.Name, "docker"); ok {
				entry, tracked = e, false
			}
		}
		rows = append(rows, func() statusRow {
			row := buildStatusRow(p, d, info, entry, tracked)
			row.InWSL = a.Scanner.WSLDetect(ctx, info, p.Detect).Installed
			row.InDocker = a.Scanner.DockerDetect(ctx, info, p.Name, p.Detect).Installed
			return row
		}())
		if d.Installed && !tracked {
			untracked++
		}
	}

	if asJSON {
		return writeJSON(a, rows)
	}

	tw := tabwriter.NewWriter(a.Out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "NAME\tSTATUS\tVERSION\tMANAGER\tWHERE\tTRACKED")
	for _, r := range rows {
		tracked := "no"
		if r.Tracked {
			tracked = "yes"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Name, r.Status, orDash(r.Version), orDash(r.Manager), r.Env, tracked)
	}
	if err := tw.Flush(); err != nil {
		return err
	}

	installed, broken, notOnPath, notInstalled := 0, 0, 0, 0
	for _, r := range rows {
		switch r.Status {
		case "installed":
			installed++
		case "broken probe":
			broken++
		case "installed but not on PATH yet":
			notOnPath++
		default:
			notInstalled++
		}
	}
	fmt.Fprintf(a.Out, "\n%d installed, %d not installed, %d installed but not on PATH in this terminal", installed, notInstalled, notOnPath)
	if broken > 0 {
		fmt.Fprintf(a.Out, ", %d with a failing version command", broken)
	}
	fmt.Fprintln(a.Out)
	if info.OS == "windows" {
		wslMsg := "WSL: no distro installed - install Ubuntu with `wsl.exe --install -d Ubuntu` to use `ia install --in wsl`"
		if info.WSLDistro != "" {
			wslMsg = fmt.Sprintf("WSL: using distro %s (managers: %s) - use `ia install --in wsl <tool>`", info.WSLDistro, orNone(info.WSLManagers))
		} else if len(info.WSLDistros) > 0 {
			wslMsg = "WSL: only Docker Desktop's internal Linux is present - install Ubuntu with `wsl.exe --install -d Ubuntu` to use `ia install --in wsl`"
		}
		fmt.Fprintln(a.Out, wslMsg)
		dockerMsg := "Docker: program not found - install Docker Desktop to use `ia install --in docker`"
		switch {
		case info.DockerAvailable && info.DockerRunning:
			dockerMsg = fmt.Sprintf("Docker: engine running (version %s) - use `ia install --in docker <tool>`; each tool gets a container ia-<tool>", info.DockerVersion)
		case info.DockerAvailable:
			dockerMsg = "Docker: installed but engine not running - start Docker Desktop to use `ia install --in docker <tool>`"
		}
		fmt.Fprintln(a.Out, dockerMsg)
	}

	switch {
	case adopt && untracked > 0:
		added := 0
		for _, r := range rows {
			if r.Tracked || r.Status == "not installed" {
				continue
			}
			mgr := r.Manager
			if mgr == "path" || mgr == "-" {
				mgr = ""
			}
			if err := st.Record(state.Entry{Name: r.Name, Version: r.Version, Manager: mgr, Env: r.Env}); err != nil {
				fmt.Fprintf(a.Err, "warning: could not record %s: %v\n", r.Name, err)
				continue
			}
			added++
		}
		fmt.Fprintf(a.Out, "Recorded %d tool(s) in ia's list. Run `ia list` to see them.\n", added)
	case untracked > 0:
		fmt.Fprintf(a.Out, "\n%d tool(s) are installed but not in ia's list yet. Run `ia status --adopt` to add them (so `ia list`, `ia upgrade` and `ia uninstall` include them), or `ia install <tool>` for one tool.\n", untracked)
	}
	fmt.Fprintf(a.Out, "Track file: %s\n", st.Path())
	return nil
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}
