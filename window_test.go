package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/test"

	"github.com/JasonGlazer/UpdateIDF/converter"
)

// These tests use the window without a screen, and the real Transition program.

const idf = "Version,8.9;\nBuilding,Test,0,Suburbs,0.04,0.4,FullExterior,25;\n"

func setup(t *testing.T, files int) (*updater, string) {
	program, err := converter.Program()
	if err != nil {
		t.Skip(err)
	}
	c, err := converter.New(program)
	if err != nil {
		t.Fatal(err)
	}
	u := newUpdater(test.NewTempApp(t), c, nil)
	folder := t.TempDir()
	for i := range files {
		os.WriteFile(filepath.Join(folder, fmt.Sprintf("file %03d.idf", i)), []byte(idf), 0o644)
	}
	u.addPaths([]string{folder})
	wait(t, func() bool { return len(u.files) == files })
	return u, folder
}

// queue has the functions for the window. The test driver of Fyne would call them at the same time.
var queue = make(chan func(), 1000)

func init() { onWindow = func(f func()) { queue <- f } }

// wait does the work of the window until something is true.
func wait(t *testing.T, done func() bool) {
	t.Helper()
	timeout := time.After(30 * time.Second)
	for !done() {
		select {
		case f := <-queue:
			f()
		case <-timeout:
			t.Fatal("it takes too long")
		}
	}
}

func number(folder string) int { entries, _ := os.ReadDir(folder); return len(entries) }

func TestConvertAll(t *testing.T) {
	u, folder := setup(t, 20)
	u.target.SetSelected("26.2.0")
	test.Tap(u.convert)
	wait(t, func() bool { return !u.running })
	if len(u.waiting()) != 0 || number(folder) != 40 || !u.convert.Disabled() {
		t.Error(len(u.waiting()), number(folder), u.convert.Disabled(), u.status.Text)
	}
	if u.selected != 0 || u.details() == "" {
		t.Error("the first file is not shown")
	}
	// a file that is added again can be converted again
	u.addPaths([]string{filepath.Join(folder, "file 003.idf")})
	wait(t, func() bool { return len(u.waiting()) == 1 })
	if len(u.files) != 20 {
		t.Error("added twice")
	}
}

func TestReplaceThenAnotherVersion(t *testing.T) {
	u, folder := setup(t, 2)
	u.target.SetSelected("9.0.0")
	u.save.SetSelected(u.save.Options[1])
	test.Tap(u.convert)
	wait(t, func() bool { return !u.running })
	if u.files[0].result.Backup != filepath.Join(folder, "file 000_V8-9.idf") || number(folder) != 4 {
		t.Error(u.files[0].result)
	}
	u.target.SetSelected("26.2.0")
	if !u.replace() || u.files[0].version != "9.0" || len(u.waiting()) != 2 {
		t.Error(u.replace(), u.files[0].version, len(u.waiting()))
	}
}

func TestStop(t *testing.T) {
	u, folder := setup(t, 200)
	test.Tap(u.convert)
	wait(t, func() bool { return u.progress.Value >= 1 })
	test.Tap(u.convert)
	wait(t, func() bool { return !u.running })
	done := 200 - len(u.waiting())
	if done == 0 || done == 200 || number(folder) != 200+done || u.convert.Disabled() {
		t.Error(done, number(folder), u.convert.Disabled())
	}
}

func TestDropAndRemove(t *testing.T) {
	u, folder := setup(t, 0)
	path := filepath.Join(folder, "Büro {1}.idf")
	os.WriteFile(path, []byte(idf), 0o644)
	// the same conversion of the address of the file as for a real drop
	u.addPaths([]string{filepath.FromSlash(storage.NewFileURI(path).Path())})
	wait(t, func() bool { return len(u.files) == 1 })
	if u.files[0].path != path || u.files[0].version != "8.9" || u.hint.Visible() {
		t.Error(u.files[0])
	}
	u.list.Select(0)
	test.Tap(u.remove)
	if len(u.files) != 0 || !u.hint.Visible() || !u.remove.Disabled() {
		t.Error("not removed")
	}
}

func TestLicenses(t *testing.T) {
	u, _ := setup(t, 0)
	u.showLicenses()
	if u.window.Canvas().Overlays().Top() == nil {
		t.Error("the licenses are not shown")
	}
	if !strings.Contains(license, "BSD 3-Clause") || !strings.Contains(energyPlusLicense, "EnergyPlus") {
		t.Error("a license is missing")
	}
}

// The license of every library must be there: run "go run ./tools/licenses" when this fails.
func TestLibraryLicenses(t *testing.T) {
	names := map[string]bool{}
	for _, l := range libraries() {
		if len(l.text) < 500 {
			t.Error(l.names, "has no license text")
		}
		for _, name := range strings.Split(l.names, "\n") {
			names[name] = true
		}
	}
	out, err := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}{{end}}{{end}}", ".").Output()
	if err != nil {
		t.Fatal(err)
	}
	modules := strings.Fields(string(out))
	if len(modules) == 0 {
		t.Error("no libraries found")
	}
	for _, name := range append(modules, "Go", "winpthreads", "MinGW-w64 runtime", "Material Design icons") {
		if !names[name] {
			t.Error("no license for", name)
		}
	}
}

func TestLanguage(t *testing.T) {
	u, _ := setup(t, 1)
	defer setLanguage("en")
	u.target.SetSelected("9.6.0")
	u.window.MainMenu().Items[0].Items[2].Action()
	if u.convert.Text != "Convertir" || u.hint.Text != "Déposez ici des fichiers ou des dossiers" || u.target.Selected != "9.6.0" || len(u.files) != 1 {
		t.Error(u.convert.Text, u.hint.Text, u.target.Selected, len(u.files))
	}
}
