package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/ncruces/zenity"

	"github.com/JasonGlazer/UpdateIDF/converter"
)

// onWindow calls a function in the goroutine of the window. The tests replace it.
var onWindow = fyne.Do

const maxMessageLines = 500 // more would make the window slow

// listedFile is a file in the list of the window.
type listedFile struct {
	path, version string
	result        *converter.Result // nil if it was not converted yet
}

// updater is the main window. Files are read and converted in other goroutines, which change the window only with onWindow.
type updater struct {
	app       fyne.App
	window    fyne.Window
	converter *converter.Converter // nil if the program does not work
	files     []*listedFile
	selected  int // index in files, or -1
	running   bool
	closing   bool // close the window when the conversion has stopped
	stop      atomic.Bool
	reading   sync.Mutex // so that files are listed in the order in which they were added

	add, addFolder, remove, clear, convert, openFile, openFolder *widget.Button

	list      *widget.List
	hint      *widget.Label
	target    *widget.Select
	save      *widget.RadioGroup
	keepSteps *widget.Check
	messages  *widget.Label
	progress  *widget.ProgressBar
	status    *widget.Label
}

func newUpdater(a fyne.App, c *converter.Converter, problem error) *updater {
	u := &updater{app: a, converter: c, selected: -1}
	setLanguage(a.Preferences().StringWithFallback("language", "en"))
	u.window = a.NewWindow("UpdateIDF")
	u.window.SetMaster()
	u.window.Resize(fyne.NewSize(960, 680))
	u.window.SetOnDropped(func(_ fyne.Position, items []fyne.URI) {
		var paths []string
		for _, item := range items {
			if item.Scheme() == "file" {
				paths = append(paths, filepath.FromSlash(item.Path()))
			}
		}
		u.addPaths(paths)
	})
	u.window.SetCloseIntercept(func() {
		if u.running { // the files that are being converted now are completed first, see finished
			u.closing = true
			u.stop.Store(true)
			u.status.SetText(tr("Stopping..."))
			return
		}
		u.window.Close()
	})
	version := ""
	if c != nil {
		// the newest version the program knows may not be released yet, so start with the EnergyPlus that is installed
		if version = c.InstalledVersion(); version == "" {
			version = c.Versions[len(c.Versions)-1]
		}
	}
	u.build(version)
	if problem != nil {
		u.status.SetText(tr("The conversion program was not found") + ": " + problem.Error())
	}
	return u
}

// build makes everything in the window. It is called again when the language changes.
func (u *updater) build(version string) {
	settings := u.app.Preferences()

	u.add = widget.NewButtonWithIcon(tr("Add Files..."), theme.FileIcon(), u.chooseFiles)
	u.addFolder = widget.NewButtonWithIcon(tr("Add Folder..."), theme.FolderOpenIcon(), u.chooseFolder)
	u.remove = widget.NewButtonWithIcon(tr("Remove"), theme.ContentRemoveIcon(), u.removeSelected)
	u.clear = widget.NewButtonWithIcon(tr("Clear List"), theme.ContentClearIcon(), func() {
		u.files, u.selected = nil, -1
		u.list.UnselectAll()
		u.status.SetText("")
		u.refresh()
	})

	u.list = widget.NewList(
		func() int { return len(u.files) },
		func() fyne.CanvasObject { return newRow() },
		func(i widget.ListItemID, o fyne.CanvasObject) { u.showRow(u.files[i], o.(*fyne.Container)) },
	)
	u.list.OnSelected = func(i widget.ListItemID) { u.selected = i; u.refresh() }
	header := newRow()
	setRow(header, widget.MediumImportance, tr("File"), tr("Version"), tr("Result"), tr("Folder"))
	for _, o := range header.Objects {
		o.(*widget.Label).TextStyle.Bold = true
	}
	u.hint = widget.NewLabel(tr("Drop files or folders here"))
	u.hint.SizeName, u.hint.Importance = theme.SizeNameSubHeadingText, widget.LowImportance

	u.save = widget.NewRadioGroup(nil, func(string) { settings.SetBool("replace", u.replace()) })
	u.save.Horizontal, u.save.Required = true, true
	u.keepSteps = widget.NewCheck(tr("Keep Intermediate Versions of Files?"), func(on bool) { settings.SetBool("keepSteps", on) })
	u.keepSteps.Checked = settings.Bool("keepSteps")
	u.target = widget.NewSelect(nil, nil)
	if u.converter != nil {
		u.target.Options = slices.Clone(u.converter.Versions[1:])
		slices.Reverse(u.target.Options)
	}
	u.target.Selected = version
	u.showSaveOptions(settings.Bool("replace"))
	u.target.OnChanged = func(string) { u.targetChanged() }
	u.convert = widget.NewButtonWithIcon(tr("Convert"), theme.MediaPlayIcon(), u.convertOrStop)
	u.convert.Importance = widget.HighImportance

	u.messages = widget.NewLabel("")
	u.messages.Wrapping, u.messages.Selectable = fyne.TextWrapWord, true
	u.openFile = widget.NewButton(tr("Open File"), func() { u.open(false) })
	u.openFolder = widget.NewButton(tr("Open Directory"), func() { u.open(true) })
	u.progress = widget.NewProgressBar()
	u.status = widget.NewLabel("")
	u.status.Truncation = fyne.TextTruncateEllipsis

	files := container.NewBorder(
		container.NewVBox(container.NewHBox(u.add, u.addFolder, u.remove, u.clear), header, widget.NewSeparator()),
		container.NewVBox(
			widget.NewSeparator(),
			container.NewBorder(nil, nil, container.NewHBox(widget.NewLabel(tr("Convert to version")), u.target), u.convert, u.save),
			u.keepSteps,
		),
		nil, nil,
		container.NewStack(u.list, container.NewCenter(u.hint)),
	)
	details := container.NewBorder(
		widget.NewLabelWithStyle(tr("Messages for the selected file"), fyne.TextAlignLeading, fyne.TextStyle{Bold: true}),
		container.NewHBox(u.openFile, u.openFolder), nil, nil, container.NewVScroll(u.messages),
	)
	split := container.NewVSplit(files, details)
	split.Offset = 0.62
	bottom := container.NewBorder(nil, nil, container.NewGridWrap(fyne.NewSize(180, u.progress.MinSize().Height), u.progress), nil, u.status)
	u.window.SetContent(container.NewPadded(container.NewBorder(nil, bottom, nil, nil, split)))
	u.window.SetMainMenu(u.menu())
	u.refresh()
}

func (u *updater) menu() *fyne.MainMenu {
	menu := fyne.NewMenu(tr("Menu"))
	for _, l := range languages {
		menu.Items = append(menu.Items, fyne.NewMenuItem(l.menu, func() {
			if u.running {
				return
			}
			u.app.Preferences().SetString("language", l.code)
			setLanguage(l.code)
			u.selected = -1
			u.build(u.target.Selected)
		}))
	}
	menu.Items = append(menu.Items, fyne.NewMenuItemSeparator(), fyne.NewMenuItem(tr("About..."), func() {
		dialog.ShowInformation(tr("About..."), tr("ABOUT"), u.window)
	}), fyne.NewMenuItem(tr("Licenses..."), u.showLicenses))
	return fyne.NewMainMenu(menu)
}

// showLicenses shows the licenses of this program, of EnergyPlus for the Transition program that is built in, and of the
// libraries.
func (u *updater) showLicenses() {
	text := func(license string) fyne.CanvasObject {
		label := widget.NewLabel(strings.ReplaceAll(license, "\r", ""))
		label.Wrapping = fyne.TextWrapWord
		return container.NewVScroll(label)
	}
	tabs := container.NewAppTabs(
		container.NewTabItem("UpdateIDF", text(license)),
		container.NewTabItem("Transition (EnergyPlus)", text(energyPlusLicense)),
		container.NewTabItem(tr("Libraries"), libraryView()),
	)
	d := dialog.NewCustom(tr("Licenses..."), "OK", tabs, u.window)
	d.Resize(fyne.NewSize(820, 560))
	d.Show()
}

// libraryView is a list of the libraries, with the license of the selected one next to it.
func libraryView() fyne.CanvasObject {
	all := libraries()
	text := widget.NewLabel("")
	text.Wrapping = fyne.TextWrapWord
	scroll := container.NewVScroll(text)
	list := widget.NewList(
		func() int { return len(all) },
		func() fyne.CanvasObject {
			label := widget.NewLabel("")
			label.Truncation = fyne.TextTruncateEllipsis
			return label
		},
		func(i widget.ListItemID, item fyne.CanvasObject) {
			item.(*widget.Label).SetText(strings.ReplaceAll(all[i].names, "\n", ", "))
		})
	list.OnSelected = func(i widget.ListItemID) {
		text.SetText(all[i].names + "\n\n" + all[i].text)
		scroll.ScrollToTop()
	}
	list.Select(0)
	split := container.NewHSplit(list, scroll)
	split.Offset = 0.35
	return split
}

// refresh shows the state of the list and of the conversion.
func (u *updater) refresh() {
	enable := func(on bool, widgets ...fyne.Disableable) {
		for _, w := range widgets {
			if on {
				w.Enable()
			} else {
				w.Disable()
			}
		}
	}
	idle := !u.running
	enable(idle, u.add, u.addFolder, u.save, u.keepSteps, u.target)
	enable(idle && u.selected >= 0, u.remove)
	enable(idle && len(u.files) > 0, u.clear)
	enable(u.selected >= 0, u.openFile, u.openFolder)
	if idle {
		u.convert.SetText(tr("Convert"))
		u.convert.SetIcon(theme.MediaPlayIcon())
		enable(u.converter != nil && len(u.waiting()) > 0, u.convert)
	} else {
		u.convert.SetText(tr("Stop"))
		u.convert.SetIcon(theme.MediaStopIcon())
		enable(!u.stop.Load(), u.convert)
	}
	if len(u.files) == 0 {
		u.hint.Show()
	} else {
		u.hint.Hide()
	}
	u.list.Refresh()
	u.messages.SetText(u.details())
}

// region the list

// newRow makes a row of the list: name, version, result, and folder.
func newRow() *fyne.Container {
	labels := make([]fyne.CanvasObject, 4)
	for i := range labels {
		label := widget.NewLabel("")
		label.Truncation = fyne.TextTruncateEllipsis
		labels[i] = label
	}
	return container.New(columns{}, labels...)
}

// setRow shows the texts of a row. The importance gives the color of the result.
func setRow(row *fyne.Container, importance widget.Importance, texts ...string) {
	for i, text := range texts {
		label := row.Objects[i].(*widget.Label)
		if i == 2 {
			label.Importance = importance
		}
		label.SetText(text)
	}
}

func (u *updater) showRow(f *listedFile, row *fyne.Container) {
	version, result, importance := f.version, "", widget.MediumImportance
	if version == "" {
		version = tr("Unknown")
	}
	if r := f.result; r != nil {
		result = tr(string(r.Status))
		if n := r.Errors; n > 0 {
			result += fmt.Sprintf(" (%d)", n)
		} else if n := r.Warnings; n > 0 {
			result += fmt.Sprintf(" (%d)", n)
		}
		importance = map[converter.Status]widget.Importance{
			converter.Converted: widget.SuccessImportance,
			converter.Warnings:  widget.WarningImportance,
			converter.Errors:    widget.DangerImportance,
			converter.Failed:    widget.DangerImportance,
			converter.Current:   widget.MediumImportance,
		}[r.Status]
	}
	setRow(row, importance, filepath.Base(f.path), version, result, filepath.Dir(f.path))
}

// columns is the layout of a row. The file name and the folder get the space that the other two do not need.
type columns struct{}

func (columns) MinSize(objects []fyne.CanvasObject) fyne.Size {
	return fyne.NewSize(600, objects[0].MinSize().Height)
}

func (columns) Layout(objects []fyne.CanvasObject, size fyne.Size) {
	const version, result = 90, 250
	rest, x := size.Width-version-result, float32(0)
	for i, width := range []float32{rest * 0.42, version, result, rest * 0.58} {
		objects[i].Move(fyne.NewPos(x, 0))
		objects[i].Resize(fyne.NewSize(width, size.Height))
		x += width
	}
}

func (u *updater) chooseFiles() {
	go func() { // the dialog of the system waits for an answer
		names, err := zenity.SelectFileMultiple(zenity.Title(tr("Open File for Transition")), zenity.Filename(u.lastFolder()),
			zenity.FileFilters{{Name: "EnergyPlus", Patterns: []string{"*.idf", "*.imf", "*.lst"}, CaseFold: true}})
		u.chosen(names, err)
	}()
}

func (u *updater) chooseFolder() {
	go func() {
		name, err := zenity.SelectFile(zenity.Directory(), zenity.Filename(u.lastFolder()))
		u.chosen([]string{name}, err)
	}()
}

func (u *updater) lastFolder() string {
	folder := u.app.Preferences().String("folder")
	if folder == "" {
		return ""
	}
	return folder + string(filepath.Separator)
}

func (u *updater) chosen(names []string, err error) {
	if err == zenity.ErrCanceled {
		return
	}
	onWindow(func() {
		if err != nil {
			dialog.ShowError(err, u.window)
			return
		}
		u.app.Preferences().SetString("folder", filepath.Dir(names[0]))
		u.addPaths(names)
	})
}

// addPaths adds files, the input files in folders, and the files named in .lst files to the list.
func (u *updater) addPaths(paths []string) {
	if u.running || len(paths) == 0 {
		return
	}
	u.status.SetText(tr("Looking for files..."))
	go func() {
		u.reading.Lock()
		defer u.reading.Unlock()
		var found []*listedFile
		for _, path := range converter.FindInputFiles(paths) {
			f := &listedFile{path: path}
			var err error
			if f.version, err = converter.ReadVersion(path); err != nil {
				f.result = &converter.Result{Status: converter.Failed, Messages: err.Error()}
			}
			found = append(found, f)
		}
		onWindow(func() {
			for _, f := range found { // a file that is in the list already starts again
				if i := slices.IndexFunc(u.files, func(old *listedFile) bool { return old.path == f.path }); i < 0 {
					u.files = append(u.files, f)
				} else if !u.running {
					u.files[i] = f
				}
			}
			if len(found) == 0 {
				u.status.SetText(tr("No .idf or .imf files were found"))
			} else if !u.running {
				u.status.SetText("")
			}
			u.refresh()
		})
	}()
}

func (u *updater) removeSelected() {
	u.files = slices.Delete(u.files, u.selected, u.selected+1)
	u.selected = -1
	u.list.UnselectAll()
	u.refresh()
}

// details returns the text for the file that is selected.
func (u *updater) details() string {
	if u.selected < 0 || u.files[u.selected].result == nil {
		return ""
	}
	r := u.files[u.selected].result
	var lines []string
	if r.Output != "" {
		lines = append(lines, tr("New file: ")+r.Output)
	}
	if r.Backup != "" {
		lines = append(lines, tr("Copy of the original: ")+r.Backup)
	}
	for _, extra := range r.Extra {
		lines = append(lines, tr("Also written: ")+extra)
	}
	if r.Errors > 0 && r.Output != "" {
		lines = append(lines, tr("Objects with errors may be missing from the new file."))
	}
	if r.Messages != "" {
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, strings.Split(r.Messages, "\n")...)
	}
	if more := len(lines) - maxMessageLines; more > 0 {
		lines = append(lines[:maxMessageLines], fmt.Sprintf("... (+%d)", more))
	}
	return strings.Join(lines, "\n")
}

// open opens the new file, or the original if there is none, or its folder, in the program the system uses for it.
func (u *updater) open(folder bool) {
	f := u.files[u.selected]
	path := f.path
	if f.result != nil && f.result.Output != "" {
		path = f.result.Output
	}
	if folder {
		path = filepath.Dir(path)
	}
	var command *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		command = exec.Command("rundll32", "url.dll,FileProtocolHandler", path)
	case "darwin":
		command = exec.Command("open", path)
	default:
		command = exec.Command("xdg-open", path)
	}
	command.Stderr = os.Stderr
	if err := command.Start(); err != nil {
		dialog.ShowError(err, u.window)
	}
}

// endregion

// region converting

func (u *updater) replace() bool {
	return u.save.Selected != "" && u.save.Selected == u.save.Options[1]
}

// showSaveOptions shows the choice between a new file, with an example of its name, and replacing the original.
func (u *updater) showSaveOptions(replace bool) {
	u.save.Options = []string{
		fmt.Sprintf("%s (..._%s.idf)", tr("Save as a new file"), converter.Label(u.target.Selected)),
		tr("Replace the original and keep a copy of it"),
	}
	u.save.Selected = u.save.Options[0]
	if replace {
		u.save.Selected = u.save.Options[1]
	}
	u.save.Refresh()
}

// targetChanged makes it possible to convert files again that were converted to another version.
func (u *updater) targetChanged() {
	u.showSaveOptions(u.replace())
	for _, f := range u.files {
		if f.result != nil && f.result.Backup != "" { // the file itself was replaced
			f.version, _ = converter.ReadVersion(f.path)
		}
		f.result = nil
	}
	u.refresh()
}

// waiting returns the files that have no result yet.
func (u *updater) waiting() (files []*listedFile) {
	for _, f := range u.files {
		if f.result == nil {
			files = append(files, f)
		}
	}
	return files
}

func (u *updater) convertOrStop() {
	if u.running {
		u.stop.Store(true)
		u.status.SetText(tr("Stopping..."))
		u.refresh()
		return
	}
	files := u.waiting()
	u.running = true
	u.stop.Store(false)
	u.progress.Max = float64(len(files))
	u.progress.SetValue(0)
	u.status.SetText(tr("Converting..."))
	u.refresh()
	options := converter.Options{Target: u.target.Selected, Replace: u.replace(), KeepSteps: u.keepSteps.Checked}

	queue := make(chan *listedFile, len(files))
	for _, f := range files {
		queue <- f
	}
	close(queue)
	var workers sync.WaitGroup
	for range min(4, runtime.NumCPU()) {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for f := range queue {
				if u.stop.Load() {
					return
				}
				result := u.converter.Convert(f.path, options)
				onWindow(func() {
					f.result = &result
					u.progress.SetValue(u.progress.Value + 1)
					u.list.Refresh()
				})
			}
		}()
	}
	go func() {
		workers.Wait()
		onWindow(u.finished)
	}()
}

func (u *updater) finished() {
	u.running = false
	number := map[converter.Status]int{}
	attention := -1 // the first file that needs attention
	for i, f := range u.files {
		if f.result == nil {
			continue
		}
		number[f.result.Status]++
		if s := f.result.Status; attention < 0 && (s == converter.Failed || s == converter.Errors) {
			attention = i
		}
	}
	var texts []string
	for _, s := range []converter.Status{converter.Converted, converter.Warnings, converter.Errors, converter.Current, converter.Failed} {
		if number[s] > 0 {
			texts = append(texts, fmt.Sprintf("%s: %d", tr(string(s)), number[s]))
		}
	}
	u.status.SetText(strings.Join(texts, "   "))
	if u.selected < 0 {
		u.list.Select(max(attention, 0))
	}
	u.refresh()
	if u.closing {
		u.window.Close()
	}
}

// endregion
