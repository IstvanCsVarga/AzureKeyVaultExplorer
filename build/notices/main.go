// Command notices collects the licences of what the app contains besides its
// own code: Go itself, Go modules, and what npm puts into the page.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

const app = "github.com/IstvanCsVarga/strongroom"

// part is something in the app that somebody else wrote.
type part struct{ name, text string }

func main() {
	log.SetFlags(0)
	goos := flag.String("os", runtime.GOOS, "the system that the app is for")
	out := flag.String("out", "", "the file to write")
	flag.Parse()
	parts, err := goParts(*goos)
	if err != nil {
		log.Fatal(err)
	}
	wails := slices.IndexFunc(parts, func(p part) bool { return strings.HasPrefix(p.name, "github.com/wailsapp/wails/v3 ") })
	page, err := npmParts("frontend", map[string]string{"@wailsio/runtime": parts[wails].text})
	if err != nil {
		log.Fatal(err)
	}
	if err := os.WriteFile(*out, []byte(together(append(parts, page...))), 0o644); err != nil {
		log.Fatal(err)
	}
}

func goParts(goos string) ([]part, error) {
	texts := map[string][]string{}
	for _, arch := range []string{"amd64", "arm64"} {
		cmd := exec.Command("go", "list", "-e", "-deps", "-tags=production", "-json=Dir,ImportPath,Module,Standard,Root", app)
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+arch, "CGO_ENABLED=1")
		cmd.Stderr = os.Stderr
		found, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list: %w", err)
		}
		for list := json.NewDecoder(strings.NewReader(string(found))); list.More(); {
			var p struct {
				Dir, ImportPath, Root string
				Standard              bool
				Module                *struct {
					Path, Version, Dir string
					Replace            *struct{ Version string }
				}
			}
			if err := list.Decode(&p); err != nil {
				return nil, err
			}
			name, dir, top := "Go "+runtime.Version(), p.Root, p.Root
			switch {
			case p.Standard:
			case p.Module == nil:
				return nil, fmt.Errorf("%s belongs to no module", p.ImportPath)
			case p.Module.Path == app, p.Module.Replace != nil && p.Module.Replace.Version == "": // a folder in here
				continue
			default:
				name, dir, top = p.Module.Path+" "+p.Module.Version, p.Dir, p.Module.Dir
			}
			text, err := licences(dir, top)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if !slices.Contains(texts[name], text) {
				texts[name] = append(texts[name], text)
			}
		}
	}
	var parts []part
	for name, all := range texts {
		for _, text := range all {
			parts = append(parts, part{name, text})
		}
	}
	return parts, nil
}

// npmParts reads the lock file in dir. What is only needed for building or
// testing does not count. known has the licences of packages that come without.
func npmParts(dir string, known map[string]string) ([]part, error) {
	data, err := os.ReadFile(filepath.Join(dir, "package-lock.json"))
	if err != nil {
		return nil, err
	}
	var lock struct {
		Packages map[string]struct {
			Version string
			Dev     bool
		}
	}
	if err := json.Unmarshal(data, &lock); err != nil {
		return nil, err
	}
	var parts []part
	for path, p := range lock.Packages {
		if path == "" || p.Dev {
			continue
		}
		name := path[strings.LastIndex(path, "node_modules/")+len("node_modules/"):]
		text := known[name]
		if text == "" {
			place := filepath.Join(dir, filepath.FromSlash(path))
			if text, err = licences(place, place); err != nil {
				return nil, fmt.Errorf("%s: %w", path, err)
			}
		}
		parts = append(parts, part{name + " " + p.Version, text})
	}
	return parts, nil
}

var licence = regexp.MustCompile(`(?i)^(licen[cs]e|copying|copyright|notice|patents)([-.](md|txt|mit|bsd|apache.*))?$`)

// licences returns the texts of all licences in dir and the folders above it, up to top.
func licences(dir, top string) (string, error) {
	var texts []string
	for {
		files, err := os.ReadDir(dir)
		if err != nil {
			return "", err
		}
		for _, f := range files {
			if f.IsDir() || !licence.MatchString(f.Name()) {
				continue
			}
			text, err := os.ReadFile(filepath.Join(dir, f.Name()))
			if err != nil {
				return "", err
			}
			texts = append(texts, strings.TrimSpace(strings.ReplaceAll(string(text), "\r\n", "\n")))
		}
		if dir == top || dir == filepath.Dir(dir) {
			break
		}
		dir = filepath.Dir(dir)
	}
	if texts == nil {
		return "", errors.New("no licence found")
	}
	return strings.Join(texts, "\n\n"), nil
}

// together writes every text once, below the names that it applies to.
func together(parts []part) string {
	names := map[string][]string{}
	for _, p := range parts {
		names[p.text] = append(names[p.text], p.name)
	}
	var blocks [][2]string
	for text, all := range names {
		slices.Sort(all)
		blocks = append(blocks, [2]string{strings.Join(all, "\n"), text})
	}
	slices.SortFunc(blocks, func(a, b [2]string) int { return cmp.Compare(strings.ToLower(a[0]), strings.ToLower(b[0])) })
	var out strings.Builder
	out.WriteString("Strongroom contains work of others. Their licences follow.\n")
	for _, b := range blocks {
		fmt.Fprintf(&out, "\n%s\n\n%s\n\n%s\n", strings.Repeat("=", 80), b[0], b[1])
	}
	return out.String()
}
