// The IDF Version Updater: drop EnergyPlus input files on the window and convert them to a newer version.
package main

import (
	"os"

	"fyne.io/fyne/v2/app"

	"github.com/JasonGlazer/IDFVersionUpdaterGo/converter"
)

func main() {
	a := app.NewWithID("io.github.jasonglazer.idfversionupdater")
	var c *converter.Converter
	program, err := converter.Program()
	if err == nil {
		c, err = converter.New(program)
	}
	u := newUpdater(a, c, err)
	u.addPaths(os.Args[1:]) // files that were dropped on the icon of this program
	u.window.ShowAndRun()
}
