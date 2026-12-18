//go:build windows

package installer

import (
	"encoding/xml"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/IstvanCsVarga/strongroom/internal/update"
)

var (
	inside = flag.String("inside", "", "where TestInsideAPackage notes what it has found")
	az     = flag.String("az", "", "the folder of the az for the app that TestInsideAPackage starts")
)

// TestPackage tries the package for the Microsoft Store: it installs the app,
// starts it and removes it. Windows only installs a package that somebody it
// trusts has signed, which the Store does for its users. So this takes a copy
// that somebody else has signed, and trusts them for as long as it runs. That
// needs an administrator and counts for everybody on the computer, and the app
// then starts as its user would start it, with the az that is there. So it
// only runs where GitHub runs it, and where nobody uses Strongroom.
func TestPackage(t *testing.T) {
	if os.Getenv("STRONGROOM_PACKAGE") == "" || os.Getenv("STRONGROOM_SIGNER") == "" {
		t.Skip("STRONGROOM_PACKAGE and STRONGROOM_SIGNER do not say where the package is, and who has signed it")
	}
	if os.Getenv("GITHUB_ACTIONS") == "" {
		t.Skip("it changes the computer, and starts the app with the az of whoever uses it")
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
	b, err := os.ReadFile(filepath.Join("store", "AppxManifest.xml"))
	if err == nil {
		err = xml.Unmarshal(b, &manifest)
	}
	if err != nil {
		t.Fatalf("the manifest cannot be read: %v", err)
	}
	name, id := manifest.Identity.Name, manifest.Applications.Application.ID
	local := os.Getenv("LocalAppData")
	outside := filepath.Join(local, "Strongroom")
	if exists(outside) || powershell(t, `(Get-AppxPackage -Name `+name+`).PackageFamilyName`) != "" {
		t.Fatal("somebody uses Strongroom on this computer, and this would remove what they have")
	}

	signer := powershell(t, `(Import-Certificate -FilePath $env:STRONGROOM_SIGNER -CertStoreLocation Cert:\LocalMachine\TrustedPeople).Thumbprint`)
	t.Cleanup(func() { powershell(t, `Remove-Item Cert:\LocalMachine\TrustedPeople\`+signer) })
	powershell(t, `Add-AppxPackage -Path $env:STRONGROOM_PACKAGE`)
	remove := func() { powershell(t, `Get-AppxPackage -Name `+name+` | Remove-AppxPackage`) }
	t.Cleanup(remove)
	family := powershell(t, `(Get-AppxPackage -Name `+name+`).PackageFamilyName`)
	if family == "" {
		t.Fatal("Windows does not list the package")
	}
	folder := powershell(t, `(Get-AppxPackage -Name `+name+`).InstallLocation`)
	checkProgram(t, filepath.Join(folder, "strongroom.exe"))

	// A program in the package notes what Windows says about it, and starts the
	// app with an az of ours. While nobody has signed in, the page starts by
	// asking for the session of az, so this az shows that the page has loaded
	// and can talk to the program. What is written below AppData in a package,
	// only the package sees, so all of this is elsewhere.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Dir(os.Getenv("STRONGROOM_PACKAGE"))
	note, ours := filepath.Join(work, "inside"), filepath.Join(work, "az")
	asked := filepath.Join(ours, "asked")
	os.Remove(note)
	os.Remove(asked)
	write(t, filepath.Join(ours, "az.bat"), "@type nul > \"%~dp0asked\"\r\n@exit 1\r\n")
	t.Setenv("STRONGROOM_SELF", self)
	t.Setenv("STRONGROOM_NOTE", note)
	t.Setenv("STRONGROOM_AZ", ours)
	powershell(t, `Invoke-CommandInDesktopPackage -PreventBreakaway -PackageFamilyName `+family+` -AppId `+id+` -Command $env:STRONGROOM_SELF -Args ('-test.run=^TestInsideAPackage$ -inside="' + $env:STRONGROOM_NOTE + '" -az="' + $env:STRONGROOM_AZ + '"')`)
	soon(func() bool { return exists(note) })
	b, err = os.ReadFile(note)
	// Windows has a number for who has installed a package: 3 is the Store.
	if found := strings.Split(string(b), "\n"); len(found) != 2 || found[0] == "0" || found[0] == "3" || !strings.EqualFold(found[1], folder) {
		t.Errorf("in the package, a program finds %q, %v: want one that is not from the Store, in %s", found, err, folder)
	}
	window := findWindow(t, "Strongroom")
	if in := packageOf(t, window); !strings.HasPrefix(in, name+"_") {
		t.Errorf("the window is in the package %q", in)
	}
	if !soon(func() bool { return exists(asked) }) {
		t.Error("the page does not work")
	}
	time.Sleep(5 * time.Second)
	savePicture(t, os.Getenv("STRONGROOM_PICTURE"))
	kept := filepath.Join(local, "Packages", family)
	if webData := filepath.Join(kept, "LocalCache", "Local", "Strongroom", "WebView2", "EBWebView"); !exists(webData) {
		t.Errorf("the web view does not keep its files in %s", webData)
	}
	if exists(outside) {
		t.Errorf("the app keeps files in %s, which Windows does not remove with the package", outside)
	}
	closeWindow(t, window)

	// As its user starts it.
	if err := exec.Command("explorer.exe", `shell:AppsFolder\`+family+`!`+id).Start(); err != nil {
		t.Fatal(err)
	}
	window = findWindow(t, "Strongroom")
	if in := packageOf(t, window); !strings.HasPrefix(in, name+"_") {
		t.Errorf("started from the list of apps, the window is in the package %q", in)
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
	in := update.CurrentPackage()
	found := fmt.Sprintf("%d\n%s", in.Origin, in.Folder)
	app := exec.Command(filepath.Join(in.Folder, "strongroom.exe"))
	app.Env = append(os.Environ(), "PATH="+*az+";"+os.Getenv("PATH"))
	if err := app.Start(); err != nil {
		found += "\n" + err.Error()
	}
	write(t, *inside+".new", found)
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
