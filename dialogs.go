//go:build !server

package main

import (
	"path/filepath"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/IstvanCsVarga/strongroom/internal/app"
)

// confirm asks the user in a dialog of the system and waits for the answer.
// Return and Escape mean no, because a script in the page could ask at the very
// moment in which somebody presses them for something else.
func confirm(wails *application.App, window application.Window, q app.Question) bool {
	answer := make(chan bool, 1)
	d := wails.Dialog.Question().SetTitle(q.Title).SetMessage(q.Text).AttachToWindow(window)
	// In the order that people are used to.
	var yes, no *application.Button
	if runtime.GOOS == "windows" {
		yes, no = d.AddButton(q.Action), d.AddButton("Cancel")
	} else {
		no, yes = d.AddButton("Cancel"), d.AddButton(q.Action)
	}
	yes.OnClick(func() { answer <- true })
	no.OnClick(func() { answer <- false })
	d.SetCancelButton(no)
	if runtime.GOOS != "darwin" { // where a button has one key only
		d.SetDefaultButton(no)
	}
	d.Show()
	return <-answer
}

// savePath lets the user choose where to save a file, and whether to replace
// one that is there. It is empty if they don't want to.
func savePath(wails *application.App, window application.Window, title, name string) (string, error) {
	files := "*" + filepath.Ext(name)
	path, err := wails.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title: title, Message: title, Filename: name, CanCreateDirectories: true, Window: window,
		Filters: []application.FileFilter{{DisplayName: files, Pattern: files}},
	}).PromptForSingleSelection()
	if err != nil && err.Error() == "cancelled by user" { // what Wails says on Windows
		return "", nil
	}
	return path, err
}
