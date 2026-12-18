package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// short names what a plan runs, in the words of the outputs.
func short(p plan) string {
	var runs []string
	for line := range strings.Lines(p.outputs()) {
		name, value, _ := strings.Cut(strings.TrimSpace(line), "=")
		switch value {
		case "true":
			runs = append(runs, name)
		case "false", "[]":
		default:
			runs = append(runs, name+"="+value)
		}
	}
	return strings.Join(runs, " ")
}

const (
	three = "checks linux macos windows"
	all   = `checks linux linux_arm macos macos_intel windows windows_arm codeql=["go","javascript-typescript","actions"]`
)

func TestWhatAChangeRuns(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []string
		want  string
	}{
		{"nothing", nil, ""},
		{"documents", []string{"README.md", "AGENTS.md", "docs/threat-model.md", "docs/images/dark.png"}, ""},
		{"what only GitHub reads", []string{
			".github/PULL_REQUEST_TEMPLATE.md", ".github/ISSUE_TEMPLATE/bug.yml", ".github/CODEOWNERS",
			".github/release.yml", ".github/dependabot.yml", ".gitignore",
		}, ""},

		{"the page", []string{"frontend/src/App.tsx"}, three + ` codeql=["javascript-typescript"]`},
		{"what the page is built from", []string{"frontend/package-lock.json"}, three + ` codeql=["javascript-typescript"]`},
		{"Go for every system", []string{"internal/app/changes.go"}, three + ` codeql=["go"]`},
		{"Go for two systems", []string{"internal/auth/cli_unix.go"}, three + ` codeql=["go"]`},
		{"what the tests of the window read", []string{"testdata/hostile.js"}, three + ` codeql=["go","javascript-typescript"]`},
		{"the page and Go", []string{"frontend/src/api.ts", "backend.go"}, three + ` codeql=["go","javascript-typescript"]`},

		{"Go for macOS", []string{"native_darwin.go"}, "checks macos macos_intel"},
		{"a test for macOS", []string{"window_darwin_test.go"}, "checks macos macos_intel"},
		{"the package for macOS", []string{"build/darwin/Info.plist"}, "checks macos macos_intel"},
		{"Go for Windows", []string{"internal/auth/cli_windows.go"}, "checks windows windows_arm"},
		{"the packages for Windows", []string{"build/windows/installer.nsi", "build/windows/store/AppxManifest.xml"}, "checks windows windows_arm"},
		{"Go for Linux", []string{"mouse_linux_test.go"}, `checks linux linux_arm codeql=["go"]`},
		{"a folder for Linux", []string{"internal/clipboard/linux/wayland.go"}, `checks linux linux_arm codeql=["go"]`},
		{"the packages for Linux", []string{"build/linux/nfpm.yaml"}, `checks linux linux_arm codeql=["go"]`},
		{"two systems", []string{"native_darwin.go", "native_windows.go"}, "checks macos macos_intel windows windows_arm"},
		{"one system and all", []string{"native_darwin.go", "main.go"}, `checks linux macos macos_intel windows codeql=["go"]`},

		{"a document next to code", []string{"README.md", "main.go"}, three + ` codeql=["go"]`},
		{"a file that moved", []string{"docs/notes.md", "internal/app/notes.go"}, three + ` codeql=["go"]`},
		{"Go where documents are", []string{"docs/example.go"}, three + ` codeql=["go"]`},
		{"a document in the code", []string{"internal/app/README.md"}, all},

		{"Go for one processor", []string{"internal/egress/proxy_linux_arm64.go"}, all},
		{"a test for one processor", []string{"sum_amd64_test.go"}, all},
		{"what Go is built from", []string{"go.mod"}, all},
		{"the sums of that", []string{"go.sum"}, all},
		{"how it is built", []string{"Taskfile.yml"}, all},
		{"how it is packaged", []string{"build/config.yml"}, all},
		{"this program", []string{"build/changes/main.go"}, all},
		{"what writes the notices of the packages", []string{"build/notices/main.go"}, all},
		{"a workflow", []string{".github/workflows/build.yml"}, all},
		{"what the workflows set up", []string{".github/setup/action.yml"}, all},
		{"a licence that goes into the packages", []string{"LICENSE"}, all},
		{"the keys that releases are signed with", []string{"internal/update/signers"}, all},
		{"line endings", []string{".gitattributes"}, all},
		{"what nobody has sorted", []string{"something/new.txt"}, all},
		{"a name that git has put in quotes", []string{`"docs/\303\244.md"`}, all},
		{"a document and what nobody has sorted", []string{"README.md", "new"}, all},
	} {
		if got := short(planFor(c.files)); got != c.want {
			t.Errorf("%s, %q:\n got %s\nwant %s", c.name, c.files, got, c.want)
		}
	}
}

func TestEverything(t *testing.T) {
	if got := short(everything()); got != all {
		t.Errorf("got %s\nwant %s", got, all)
	}
}

// A name that only one side knows would be empty for the other, and a job that
// waits for "true" would then never run.
func TestTheWorkflowsReadWhatIsWritten(t *testing.T) {
	var written []string
	for line := range strings.Lines(everything().outputs()) {
		name, _, _ := strings.Cut(line, "=")
		written = append(written, name)
	}
	slices.Sort(written)

	read := map[string][]string{}
	for _, file := range []string{"build.yml", "codeql.yml"} {
		text, err := os.ReadFile("../../.github/workflows/" + file)
		if err != nil {
			t.Fatal(err)
		}
		for _, found := range regexp.MustCompile(`(?:needs\.changes|steps\.sort)\.outputs\.(\w+)`).FindAllStringSubmatch(string(text), -1) {
			if !slices.Contains(read[file], found[1]) {
				read[file] = append(read[file], found[1])
			}
		}
		if len(read[file]) == 0 {
			t.Errorf("%s reads nothing of what this program says", file)
		}
		for _, name := range read[file] {
			if !slices.Contains(written, name) {
				t.Errorf("%s reads %q, which this program does not write: it writes %q", file, name, written)
			}
		}
		// What a job reads comes from the job "Changes", which has to pass it on.
		for _, name := range read[file] {
			if !strings.Contains(string(text), name+": ${{ steps.sort.outputs."+name+" }}") {
				t.Errorf("%s: the job Changes does not pass %q on", file, name)
			}
		}
	}
	for _, name := range written {
		if !slices.Contains(read["build.yml"], name) && !slices.Contains(read["codeql.yml"], name) {
			t.Errorf("no workflow reads %q", name)
		}
	}
}
