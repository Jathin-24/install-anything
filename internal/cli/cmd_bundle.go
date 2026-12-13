package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

// A bundle is a named list of tools saved in ia's folder.
// `ia bundle save dev git node go` saves the list. `ia install bundle:dev`
// installs every tool in it. Bundles use the same safe presets as `ia install`.

type bundleFile struct {
	Schema  int      `json:"schema"`
	Name    string   `json:"name"`
	Tools   []string `json:"tools"`
	Env     string   `json:"env,omitempty"`
	Updated string   `json:"updated,omitempty"`
}

func bundlesDir(a *App) string { return filepath.Join(a.Home, "bundles") }

func bundlePath(a *App, name string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	return filepath.Join(bundlesDir(a), name+".json")
}

func loadBundle(a *App, name string) (bundleFile, error) {
	data, err := os.ReadFile(bundlePath(a, name))
	if err != nil {
		return bundleFile{}, err
	}
	var b bundleFile
	if err := json.Unmarshal(data, &b); err != nil {
		return bundleFile{}, fmt.Errorf("bundle %q is corrupt: %w", name, err)
	}
	if b.Schema != 1 {
		return bundleFile{}, fmt.Errorf("bundle %q has unsupported schema %d", name, b.Schema)
	}
	return b, nil
}

func saveBundleFile(a *App, b bundleFile) error {
	if err := os.MkdirAll(bundlesDir(a), 0o700); err != nil {
		return err
	}
	b.Updated = time.Now().UTC().Format(time.RFC3339)
	data, err := json.MarshalIndent(b, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(bundlesDir(a), ".bundle-*")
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
	return os.Rename(tmp.Name(), bundlePath(a, b.Name))
}

func listBundles(a *App) ([]bundleFile, error) {
	files, _ := filepath.Glob(filepath.Join(bundlesDir(a), "*.json"))
	sort.Strings(files)
	var out []bundleFile
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var b bundleFile
		if err := json.Unmarshal(data, &b); err != nil {
			continue
		}
		out = append(out, b)
	}
	return out, nil
}

// expandBundleArgs replaces each bundle:name argument with its tools, in order.
// Non-bundle arguments pass through unchanged. A tool may carry @version.
func expandBundleArgs(a *App, regName string, args []string) ([]string, error) {
	_ = regName
	var out []string
	for _, arg := range args {
		name, _ := splitNameVersion(arg)
		if strings.HasPrefix(name, "bundle:") {
			bname := strings.TrimPrefix(name, "bundle:")
			b, err := loadBundle(a, bname)
			if err != nil {
				if os.IsNotExist(err) {
					return nil, fmt.Errorf("unknown bundle %q (try: ia bundle list)", bname)
				}
				return nil, err
			}
			out = append(out, b.Tools...)
			continue
		}
		out = append(out, arg)
	}
	return out, nil
}

const usageBundle = "ia bundle <save NAME tools... | list | show NAME | delete NAME>"

func init() {
	register("bundle", "Save a group of tools and install it later (ia bundle save dev git node)", cmdBundle)
}

func cmdBundle(ctx context.Context, a *App, args []string) error {
	if len(args) == 0 {
		return usagef("usage: %s", usageBundle)
	}
	sub := strings.ToLower(args[0])
	rest := args[1:]
	switch sub {
	case "list":
		bundles, err := listBundles(a)
		if err != nil {
			return err
		}
		if len(bundles) == 0 {
			fmt.Fprintln(a.Out, "No bundles saved yet. Try: ia bundle save dev git node go vscode")
			return nil
		}
		tw := tabwriter.NewWriter(a.Out, 0, 4, 2, ' ', 0)
		fmt.Fprintln(tw, "NAME\tTOOLS\tWHERE")
		for _, b := range bundles {
			where := b.Env
			if where == "" {
				where = "host"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\n", b.Name, strings.Join(b.Tools, ", "), where)
		}
		return tw.Flush()
	case "show":
		if len(rest) != 1 {
			return usagef("usage: ia bundle show <name>")
		}
		b, err := loadBundle(a, rest[0])
		if err != nil {
			if os.IsNotExist(err) {
				return fmt.Errorf("unknown bundle %q (try: ia bundle list)", rest[0])
			}
			return err
		}
		fmt.Fprintf(a.Out, "bundle %s (%d tools)\n", b.Name, len(b.Tools))
		for _, t := range b.Tools {
			fmt.Fprintf(a.Out, "  %s\n", t)
		}
		fmt.Fprintf(a.Out, "Install it with: ia install bundle:%s\n", b.Name)
		if b.Env != "" && b.Env != "host" {
			fmt.Fprintf(a.Out, "Note: this bundle was saved for %s. Install with: ia install bundle:%s --in %s\n", b.Env, b.Name, b.Env)
		}
		return nil
	case "delete", "rm":
		if len(rest) != 1 {
			return usagef("usage: ia bundle delete <name>")
		}
		p := bundlePath(a, rest[0])
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return fmt.Errorf("unknown bundle %q (try: ia bundle list)", rest[0])
		}
		if err := os.Remove(p); err != nil {
			return err
		}
		fmt.Fprintf(a.Out, "Deleted bundle %s\n", strings.ToLower(rest[0]))
		return nil
	case "save":
		fs := newFlagSet("bundle save")
		var env string
		fs.StringVar(&env, "in", "", "")
		pos, err := parse(fs, rest, "ia bundle save <name> <tool>... [--in host|wsl|docker]")
		if err != nil {
			return err
		}
		if len(pos) < 2 {
			return usagef("usage: ia bundle save <name> <tool>... [--in host|wsl|docker]")
		}
		name := strings.ToLower(pos[0])
		if name == "" || strings.ContainsAny(name, " /\\") {
			return usagef("bundle name %q is not valid (use letters, digits, - and _)", pos[0])
		}
		reg, err := a.registry(nil)
		if err != nil {
			return err
		}
		var tools []string
		seen := map[string]bool{}
		for _, t := range pos[1:] {
			tn, _ := splitNameVersion(t)
			if _, err := a.lookup(reg, tn); err != nil {
				return err
			}
			if !seen[t] {
				seen[t] = true
				tools = append(tools, t)
			}
		}
		b := bundleFile{Schema: 1, Name: name, Tools: tools, Env: env}
		if err := saveBundleFile(a, b); err != nil {
			return err
		}
		fmt.Fprintf(a.Out, "Saved bundle %s (%d tools): %s\n", name, len(tools), strings.Join(tools, ", "))
		fmt.Fprintf(a.Out, "Install it with: ia install bundle:%s\n", name)
		return nil
	default:
		return usagef("usage: %s", usageBundle)
	}
}
