package main

import (
	_ "embed"
	"strings"
)

//go:embed LICENSE
var license string

//go:embed LICENSE-EnergyPlus.txt
var energyPlusLicense string

// The licenses of the libraries, which tools/licenses collects.
//
//go:embed LICENSE-libraries.txt
var libraryLicenses string

type libraryLicense struct{ names, text string }

// libraries splits the licenses of the libraries.
func libraries() (all []libraryLicense) {
	parts := strings.Split(strings.ReplaceAll(libraryLicenses, "\r", ""), "\n"+strings.Repeat("=", 80)+"\n")
	for i := 1; i+1 < len(parts); i += 2 {
		all = append(all, libraryLicense{parts[i], strings.TrimSpace(parts[i+1])})
	}
	return all
}
