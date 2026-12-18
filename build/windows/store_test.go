//go:build windows

package installer

import (
	"encoding/xml"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/IstvanCsVarga/strongroom/internal/update"
)

var inside = flag.String("inside", "", "where TestInsideAPackage notes what it has found")

// TestPackage tries the package for the Microsoft Store: it installs the app,
// starts it and removes it. Windows only installs a package that somebody it
// trusts has signed, which the Store does for its users. So this takes a copy
// that somebody else has signed, and trusts them for as long as it runs. It
// needs an administrator, and a computer on which nobody uses Strongroom.
func TestPackage(t *testing.T) {
	if os.Getenv("STRONGROOM_PACKAGE") == "" || os.Getenv("STRONGROOM_SIGNER") == "" {
		t.Skip("STRONGROOM_PACKAGE and STRONGROOM_SIGNER do not say where the package is, and who has signed it")
	}
	var manifest struct {
		Identity struct {
			Name string `xml:",attr"`
		}
		Applications struct {
			Application struct {
				ID string `xml:"Id,attr"`
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join("store", "AppxManifest.xml")); err != nil || xml.Unmarshal(b, &manifest) != nil {
		t.Fatalf("the manifest cannot be read: %v", err)
	}
	name, id := manifest.Identity.Name, manifest.Applications.Application.ID

	signer := powershell(t, `(Import-Certificate -FilePath $env:STRONGROOM_SIGNER -CertStoreLocation Cert:\LocalMachine\TrustedPeople).Thumbprint`)
	t.Cleanup(func() { powershell(t, `Remove-Item Cert:\LocalMachine\TrustedPeople\`+signer) })
	powershell(t, `Add-AppxPackage -Path $env:STRONGROOM_PACKAGE`)
	remove := func() { powershell(t, `Get-AppxPackage -Name `+name+` | Remove-AppxPackage`) }
	t.Cleanup(remove)
	family := powershell(t, `(Get-AppxPackage -Name `+name+`).PackageFamilyName`)
	if family == "" {
		t.Fatal("Windows does not list the package")
	}
	checkProgram(t, filepath.Join(powershell(t, `(Get-AppxPackage -Name `+name+`).InstallLocation`), "strongroom.exe"))

	// A program in the package can tell that it is in one. What such a program
	// writes below AppData only the package sees, so the note is elsewhere.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(filepath.Dir(os.Getenv("STRONGROOM_PACKAGE")), "inside")
	t.Setenv("STRONGROOM_SELF", self)
	t.Setenv("STRONGROOM_NOTE", note)
	powershell(t, `Invoke-CommandInDesktopPackage -PackageFamilyName `+family+` -AppId `+id+` -Command $env:STRONGROOM_SELF -Args ('-test.run=^TestInsideAPackage$ -inside="' + $env:STRONGROOM_NOTE + '"')`)
	soon(func() bool { return exists(note) })
	if b, err := os.ReadFile(note); string(b) != "true" {
		t.Errorf("in the package, a program finds that it is in one: %q, %v", b, err)
	}

	if err := exec.Command("explorer.exe", `shell:AppsFolder\`+family+`!`+id).Start(); err != nil {
		t.Fatal(err)
	}
	window := findWindow(t, "Strongroom")
	if in := packageOf(t, window); !strings.HasPrefix(in, name+"_") {
		t.Errorf("the window is in the package %q", in)
	}
	time.Sleep(5 * time.Second)
	savePicture(t, os.Getenv("STRONGROOM_PICTURE"))
	local := os.Getenv("LocalAppData")
	kept := filepath.Join(local, "Packages", family)
	if webData := filepath.Join(kept, "LocalCache", "Local", "Strongroom", "WebView2", "EBWebView"); !exists(webData) {
		t.Errorf("the web view does not keep its files in %s", webData)
	}
	if outside := filepath.Join(local, "Strongroom"); exists(outside) {
		t.Errorf("the app keeps files in %s, which Windows does not remove with the package", outside)
	}
	closeWindow(t, window)
	remove()
	if !soon(func() bool { return !exists(kept) }) {
		t.Errorf("did not remove %s", kept)
	}
}

// TestInsideAPackage is what TestPackage starts in the package.
func TestInsideAPackage(t *testing.T) {
	if *inside == "" {
		t.Skip("it is a part of TestPackage")
	}
	write(t, *inside+".new", strconv.FormatBool(update.Packaged()))
	if err := os.Rename(*inside+".new", *inside); err != nil {
		t.Fatal(err)
	}
}

// powershell runs a script and returns what it has printed.
func powershell(t *testing.T, script string) string {
	t.Helper()
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", "$ErrorActionPreference = 'Stop'; $ProgressPreference = 'SilentlyContinue'; "+script).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", script, err, out)
	}
	return strings.TrimSpace(string(out))
}

// packageOf returns the package in which the program of a window runs.
func packageOf(t *testing.T, window uintptr) string {
	t.Helper()
	var id uint32
	if _, err := windows.GetWindowThreadProcessId(windows.HWND(window), &id); err != nil {
		t.Fatal(err)
	}
	process, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, id)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(process)
	name := make([]uint16, 256)
	length := uint32(len(name))
	code, _, _ := windows.NewLazySystemDLL("kernel32.dll").NewProc("GetPackageFullName").Call(uintptr(process), uintptr(unsafe.Pointer(&length)), uintptr(unsafe.Pointer(&name[0])))
	if code != 0 {
		return ""
	}
	return windows.UTF16ToString(name)
}
