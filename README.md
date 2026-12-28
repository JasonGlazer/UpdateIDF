# UpdateIDF (prototype)

A window that converts EnergyPlus input files to a newer version: drop files or folders on it, choose the version, press
Convert, and see what happened to each file. It is written in [Go](https://go.dev) with [Fyne](https://fyne.io), and does the same
as the prototype in Python (the branch `drag-and-drop-cpp` of EnergyPlusTransitionTools).

The conversion is done by the C++ [Transition program](https://github.com/JasonGlazer/TransitionCpp), which is built into this
program. The result is one file that needs no installation, no Python, and no EnergyPlus.

## Building

Needed: Go, and a C compiler for Fyne (gcc on Windows, Xcode's on Mac, gcc and the X11 and OpenGL headers on Linux). Go 1.21 or
newer gets the version that `go.mod` asks for by itself.

1. Put the Transition program for this system in `converter/program` (see the note there).
2. Run `go build -ldflags "-s -w -H=windowsgui" -o UpdateIDF.exe .` or, on Windows, `build.bat`.
   On Mac and Linux leave out `-H=windowsgui` and `.exe`. The first build takes several minutes.

`go test ./...` runs the tests.

GitHub does all this on Windows, Linux and Mac (Intel) for every push (`.github/workflows/build.yml`); the programs are under "Artifacts"
of each run on the Actions page. Pushing a tag such as `v0.1.0` also puts them in a draft release, to be checked and published
by hand. The version of the Transition program that is built in is set at the top of that file.

## The code

| | |
|---|---|
| `converter/converter.go` | runs the Transition program on copies in a temporary folder and saves the result |
| `converter/files.go` | finds input files, reads their version, finds the installed EnergyPlus |
| `converter/program.go` | the Transition program that is built in; `ENERGYPLUS_TRANSITION_PROGRAM` chooses another one |
| `window.go` | the window |
| `packaging` | the icon, and the app for Mac |
| `translations` | Spanish and French; a text that is missing there is shown in English |

No existing file is overwritten, except the original when "Replace the original" is chosen, and then a copy of it is made first.

The window was used only on Windows. On Linux and Mac it was only built and tested by GitHub.

## License

BSD 3-Clause, see `LICENSE`. That is also the license of the C++ Transition program that is built in. That program is based on
the Fortran Transition programs of EnergyPlus but contains none of their Fortran code. Its object definitions and lists of
variables come from EnergyPlus files. The EnergyPlus license, a BSD license with additional terms, is in
`LICENSE-EnergyPlus.txt`. Include all three license files when you distribute the source. The
program itself shows them with Menu, Licenses.

The licenses of Fyne, the other libraries, and the fonts and icons are in `LICENSE-libraries.txt`. After a change of the
libraries in `go.mod`, write that file again with `go run ./tools/licenses`; a test fails when one is missing.

This is not an official EnergyPlus product.
