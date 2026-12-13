package cli

import (
	"errors"
	"flag"
	"io"
	"os"
	"strings"

	"github.com/Jathin-24/install-anything/internal/scanner"
)

func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	return fs
}

func isBool(f *flag.Flag) bool {
	b, ok := f.Value.(interface{ IsBoolFlag() bool })
	return ok && b.IsBoolFlag()
}

// parse lets flags appear anywhere ("ia install git --yes"), unlike the
// standard library which stops at the first positional argument.
func parse(fs *flag.FlagSet, args []string, usage string) ([]string, error) {
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if len(arg) > 1 && arg[0] == '-' {
			flags = append(flags, arg)
			name := strings.TrimLeft(arg, "-")
			if strings.Contains(name, "=") {
				continue
			}
			if f := fs.Lookup(name); f != nil && !isBool(f) && i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, arg)
	}
	if err := fs.Parse(flags); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil, usagef("usage: %s", usage)
		}
		return nil, usagef("%v\nusage: %s", err, usage)
	}
	return pos, nil
}

type stringList []string

func (s *stringList) String() string     { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error { *s = append(*s, v); return nil }

// opFlags are shared by install, upgrade and uninstall.
type opFlags struct {
	yes   bool
	dry   bool
	via   string
	in    string
	files stringList
	// refresh tells Docker installs to remove the old ia-<tool>
	// container first, so the tool lands on a clean, current image.
	refresh bool
	// noAutoRetry turns off the one automatic retry on a network failure.
	noRetry bool
	// retry is true unless --no-retry was given.
	retry bool
	// distro picks one WSL distro by name (for --in wsl). It is also read
	// from the IA_WSL_DISTRO environment variable; the flag wins.
	distro string
}

func (f *opFlags) bind(fs *flag.FlagSet) {
	fs.BoolVar(&f.yes, "yes", false, "")
	fs.BoolVar(&f.yes, "y", false, "")
	fs.BoolVar(&f.dry, "dry-run", false, "")
	fs.StringVar(&f.via, "via", "", "")
	fs.StringVar(&f.in, "in", "", "")
	fs.Var(&f.files, "preset-file", "")
	fs.BoolVar(&f.refresh, "refresh", false, "")
	fs.BoolVar(&f.noRetry, "no-retry", false, "")
	fs.StringVar(&f.distro, "distro", "", "")
	f.retry = true
}

// finalize sets derived fields after flag parsing. It turns
// --no-retry off (retry=false) and keeps the default on.
func (f *opFlags) finalize() {
	if f.noRetry {
		f.retry = false
	}
}

// distroName returns the WSL distro to use, from the flag or IA_WSL_DISTRO.
func (f *opFlags) distroName() string {
	if f.distro != "" {
		return f.distro
	}
	return os.Getenv("IA_WSL_DISTRO")
}

// applyDistro rewrites info so the planner uses the named distro for --in wsl.
// The named distro must be installed and must not be Docker Desktop's
// hidden Linux. When it is valid, info.WSLDistro is set to it and
// info.WSLManagers is rescanned by the caller (see rescanWSLManagers).
// An unknown name returns a plain error listing the real distros.
func applyDistro(info *scanner.Info, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	for _, d := range info.WSLDistros {
		if strings.EqualFold(d, name) {
			if strings.EqualFold(d, "docker-desktop") {
				return &usageError{msg: "distro \"" + d + "\" is Docker Desktop's own hidden Linux and cannot install tools. Pick another distro from `wsl.exe --list -v`."}
			}
			info.WSLDistro = d
			info.WSLManagers = nil // caller rescans for this distro
			return nil
		}
	}
	avail := "none"
	if len(info.WSLDistros) > 0 {
		avail = strings.Join(info.WSLDistros, ", ")
	}
	return &usageError{msg: "no WSL distro named \"" + name + "\" (installed: " + avail + "). Run `wsl.exe --list -v` to see them."}
}

// splitNameVersion turns "node@20" into ("node", "20").
func splitNameVersion(arg string) (string, string) {
	name, ver, _ := strings.Cut(arg, "@")
	return strings.ToLower(name), ver
}
