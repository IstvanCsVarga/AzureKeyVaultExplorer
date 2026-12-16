// Strongroom is a desktop app for Azure Key Vault.
package main

import (
	"embed"
	"io/fs"
	"log"
	"log/slog"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/IstvanCsVarga/strongroom/internal/app"
	"github.com/IstvanCsVarga/strongroom/internal/clipboard"
)

//go:embed all:frontend/dist
var files embed.FS

var version = "dev" // set by the release build

func main() {
	log.SetFlags(0)
	o, err := backend()
	if err != nil {
		log.Fatal(err)
	}
	if err := run(o, files, newBoard()); err != nil {
		log.Fatal(err)
	}
}

// run shows page in the window until the user quits.
func run(o app.Options, page fs.FS, board clipboard.Board) error {
	id := "io.github.istvancsvarga.strongroom"
	if o.Demo {
		id += ".demo"
	}
	var wails *application.App
	var window *application.WebviewWindow
	o.Clipboard, o.Version = clipboard.New(board), version
	o.OpenURL = func(link string) error { return wails.Browser.OpenURL(link) }
	o.Confirm = func(q app.Question) bool { return confirm(wails, window, q) }
	o.SavePath = func(title, name string) (string, error) { return savePath(wails, window, title, name) }

	wails = application.New(application.Options{
		Name:        "Strongroom",
		Description: "A desktop app for Azure Key Vault",
		Logger:      logger(),
		Services:    []application.Service{application.NewService(app.New(o))},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(page),
			Middleware: protect,
		},
		// Two copies would undo each other's changes, and one could bring back
		// the tokens that the other has just deleted.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: id,
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.Restore()
					window.Focus()
				}
			},
		},
		OnShutdown: func() { _ = o.Clipboard.Flush() },
		Mac:        application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		Windows: application.WindowsOptions{
			// The page and its calls never leave the app, so the web view needs
			// no address. Without any, it cannot leave for another page either.
			AdditionalBrowserArgs: []string{`--host-resolver-rules="MAP * ~NOTFOUND"`},
		},
	})
	wails.Menu.SetApplicationMenu(menu(wails))

	// Wails would show windows made now in no particular order with the rest.
	wails.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		if err := application.InvokeSyncWithError(refuseNavigation); err != nil {
			log.Fatal(err)
		}
		window = wails.Window.NewWithOptions(windowOptions(o.Store.Get().Theme, wails.Env.IsDarkMode()))
	})
	return wails.Run()
}

// windowOptions takes the user's theme and whether the system is dark.
func windowOptions(theme string, dark bool) application.WebviewWindowOptions {
	// Seen until the page has drawn itself, so the same as --bg in its style.
	background := application.NewRGB(0xff, 0xff, 0xff)
	if theme == "dark" || theme == "system" && dark {
		background = application.NewRGB(0x15, 0x19, 0x1a)
	}
	denied := map[application.PermissionType]application.Permission{}
	for p := application.PermissionMicrophone; p <= application.PermissionClipboardRead; p++ {
		denied[p] = application.PermissionDeny
	}
	return application.WebviewWindowOptions{
		Title:     "Strongroom",
		Width:     1240,
		Height:    780,
		MinWidth:  820,
		MinHeight: 520,
		// The page says where the window can be dragged.
		Mac:              application.MacWindow{TitleBar: application.MacTitleBarHiddenInset},
		BackgroundColour: background,
		Permissions:      denied,
		// macOS has its own shortcuts for this in the menu.
		KeyBindings: map[string]func(application.Window){
			"Ctrl+=": func(w application.Window) { w.ZoomIn() },
			"Ctrl+-": func(w application.Window) { w.ZoomOut() },
			"Ctrl+0": func(w application.Window) { w.ZoomReset() },
		},
		URL: "/",
	}
}

// menu is what macOS shows at the top of the screen. The usual one of Wails
// has entries that reload the page and that leave it for a website.
func menu(wails *application.App) *application.Menu {
	m := wails.NewMenu()
	m.AddRole(application.AppMenu)
	m.AddRole(application.EditMenu)
	view := m.AddSubmenu("View")
	view.AddRole(application.ResetZoom)
	view.AddRole(application.ZoomIn)
	view.AddRole(application.ZoomOut)
	view.AddSeparator()
	view.AddRole(application.ToggleFullscreen)
	m.AddRole(application.WindowMenu)
	return m
}

// logger leaves out what Wails logs at lower levels: every call from the page
// with its result, so secrets too.
func logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelWarn}))
}
