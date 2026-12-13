package cli

import (
	"errors"
	"flag"
	"io"
	"strings"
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
}

func (f *opFlags) bind(fs *flag.FlagSet) {
	fs.BoolVar(&f.yes, "yes", false, "")
	fs.BoolVar(&f.yes, "y", false, "")
	fs.BoolVar(&f.dry, "dry-run", false, "")
	fs.StringVar(&f.via, "via", "", "")
	fs.StringVar(&f.in, "in", "", "")
	fs.Var(&f.files, "preset-file", "")
}

// splitNameVersion turns "node@20" into ("node", "20").
func splitNameVersion(arg string) (string, string) {
	name, ver, _ := strings.Cut(arg, "@")
	return strings.ToLower(name), ver
}
