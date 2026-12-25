// Package converter converts EnergyPlus input files with the C++ Transition program, which knows every version.
package converter

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Status tells what happened to a file. The texts are also the keys of the translations.
type Status string

const (
	Converted Status = "Converted"
	Warnings  Status = "Converted, with warnings"
	Errors    Status = "Converted, check errors" // objects may have been left out of the new file
	Current   Status = "Already this version or newer"
	Failed    Status = "Failed"
)

// companions are converted together with the input file that has the same name.
var companions = []string{".rvi", ".mvi"}

// Options tells how to convert.
type Options struct {
	Target    string // one of Converter.Versions
	Replace   bool   // replace the original and keep a copy of it, instead of writing a new file
	KeepSteps bool   // also keep the file as it is after each version step
}

// Result tells what was done.
type Result struct {
	Status           Status
	Messages         string
	Warnings, Errors int
	Output           string   // the converted input file
	Backup           string   // the copy of the original, when it was replaced
	Extra            []string // other files that were written
}

// Converter runs the Transition program.
type Converter struct {
	Versions []string
	run      func(folder string, arguments ...string) (string, error)
}

// New starts the program to ask which versions it knows.
func New(program string) (*Converter, error) {
	return newConverter(func(folder string, arguments ...string) (string, error) {
		command := exec.Command(program, arguments...)
		command.Dir = folder
		hideWindow(command)
		output, err := command.CombinedOutput()
		return utf8(output), err
	})
}

func newConverter(run func(string, ...string) (string, error)) (*Converter, error) {
	list, err := run("", "--list")
	if err != nil {
		return nil, err
	}
	c := &Converter{Versions: strings.Fields(list), run: run}
	if len(c.Versions) == 0 {
		return nil, errors.New("the conversion program does not list any versions")
	}
	return c, nil
}

var versionPattern = regexp.MustCompile(`^\s*(\d+)(?:\.(\d+))?(?:\.(\d+))?`)

// FullVersion returns the version the program knows for "9", "9.0", "9.0.0" or "9.0.0.001" (all 9.0.0), or a blank.
func (c *Converter) FullVersion(text string) string {
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return ""
	}
	number := func(i int) int { n, _ := strconv.Atoi(match[i]); return n }
	for _, patch := range []int{number(3), 0} {
		if v := fmt.Sprintf("%d.%d.%d", number(1), number(2), patch); slices.Contains(c.Versions, v) {
			return v
		}
	}
	return ""
}

// Convert converts one .idf or .imf file, and the .rvi and .mvi files with the same name.
//
// The program works on copies in a temporary folder. Nothing is written next to the original before the conversion is
// complete, and no existing file is overwritten, except the original itself with Options.Replace, after a copy is made.
func (c *Converter) Convert(path string, options Options) Result {
	result, err := c.convert(path, options)
	if err != nil {
		result.Status = Failed
		result.Messages = strings.TrimSpace(result.Messages + "\n" + err.Error())
	}
	return result
}

func (c *Converter) convert(path string, options Options) (result Result, err error) {
	if !IsInputFile(path) {
		return result, errors.New("Only .idf and .imf files can be converted.")
	}
	text, err := ReadVersion(path)
	if err != nil {
		return result, err
	}
	source := c.FullVersion(text)
	if text == "" {
		return result, errors.New("The file has no Version object.")
	} else if source == "" {
		return result, fmt.Errorf("Version %s is not known to this program.", text)
	}
	if slices.Index(c.Versions, source) >= slices.Index(c.Versions, options.Target) {
		return Result{Status: Current}, nil
	}

	work, err := os.MkdirTemp("", "energyplus_transition_")
	if err != nil {
		return result, err
	}
	defer os.RemoveAll(work)
	base := strings.TrimSuffix(path, filepath.Ext(path))
	files := []pair{{path, "in" + strings.ToLower(filepath.Ext(path))}}
	for _, extension := range companions {
		if exists(base + extension) {
			files = append(files, pair{base + extension, "in" + extension})
		}
	}
	for _, f := range files {
		if err = copyNew(f.original, filepath.Join(work, f.name)); err != nil {
			return result, err
		}
	}
	arguments := []string{files[0].name, "--to", options.Target}
	if options.KeepSteps {
		arguments = append(arguments, "--save-steps")
	}
	output, runError := c.run(work, arguments...)
	audit, _ := os.ReadFile(filepath.Join(work, "Transition.audit"))
	result.Messages, result.Warnings, result.Errors = readMessages(utf8(audit))
	if runError != nil {
		if result.Messages == "" {
			result.Messages = strings.TrimSpace(output)
		}
		return result, runError
	}
	if v, _ := ReadVersion(filepath.Join(work, files[0].name)); c.FullVersion(v) != options.Target {
		return result, errors.New("The conversion stopped early.")
	}
	switch {
	case result.Errors > 0:
		result.Status = Errors
	case result.Warnings > 0:
		result.Status = Warnings
	default:
		result.Status = Converted
	}
	return result, c.save(&result, work, files, source, options)
}

// pair is a file and its name in the temporary folder.
type pair struct{ original, name string }

// save puts the converted files next to the originals.
func (c *Converter) save(result *Result, work string, files []pair, source string, options Options) error {
	extension := filepath.Ext(files[0].name)
	base := strings.TrimSuffix(files[0].original, filepath.Ext(files[0].original))
	extensions := []string{}
	for _, f := range files {
		extensions = append(extensions, filepath.Ext(f.name))
	}
	first, last := slices.Index(c.Versions, source), slices.Index(c.Versions, options.Target)
	for _, step := range c.Versions[first+1 : last] {
		stepFile := filepath.Join(work, "in_V"+step+extension) // only there when the steps were asked for
		if exists(stepFile) {
			name := freeName(base+"_"+Label(step), extension) + extension
			if err := copyNew(stepFile, name); err != nil {
				return err
			}
			result.Extra = append(result.Extra, name)
		}
	}

	label := Label(options.Target)
	if options.Replace {
		label = Label(source)
	}
	other := freeName(base+"_"+label, extensions...)
	for i, f := range files {
		converted, name := filepath.Join(work, f.name), other+extensions[i]
		written := name
		if options.Replace {
			written = f.original
			if err := copyNew(f.original, name); err != nil {
				return err
			}
			// written under another name first, so that the original is never left half written
			temporary := freeName(base+"_new", extensions[i]) + extensions[i]
			if err := copyNew(converted, temporary); err != nil {
				return err
			}
			if err := os.Rename(temporary, f.original); err != nil {
				os.Remove(temporary)
				return err
			}
		} else if err := copyNew(converted, name); err != nil {
			return err
		}
		if i > 0 {
			result.Extra = append(result.Extra, written)
		} else if result.Output = written; options.Replace {
			result.Backup = name
		}
	}
	return nil
}

// Label returns the version as it is used in file names: 26.2.0 becomes V26-2 and 1.0.1 becomes V1-0-1.
func Label(version string) string {
	return "V" + strings.ReplaceAll(strings.TrimSuffix(version, ".0"), ".", "-")
}

// freeName returns the path without extension, with a number added if a file with one of the extensions exists.
func freeName(base string, extensions ...string) string {
	taken := func(name string) bool {
		return slices.ContainsFunc(extensions, func(e string) bool { return exists(name + e) })
	}
	name := base
	for n := 2; taken(name); n++ {
		name = fmt.Sprintf("%s (%d)", base, n)
	}
	return name
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// copyNew copies a file. It fails if there is a file with the new name.
func copyNew(from, to string) (err error) {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}

var messagePattern = regexp.MustCompile(`^\s*\*\*\s*(Warning|Severe|Fatal|~~~)\s*\*\*\s?(.*)`)

// readMessages returns the warnings and errors under the version step they belong to, and the number of each.
func readMessages(audit string) (text string, warnings, errorCount int) {
	var lines []string
	heading := ""
	for _, line := range strings.Split(audit, "\n") {
		line = strings.TrimRight(line, "\r ")
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "Conversion ") && strings.Contains(t, "=>") {
			heading = t
		}
		match := messagePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		if heading != "" {
			if len(lines) > 0 {
				lines = append(lines, "")
			}
			lines = append(lines, heading)
			heading = ""
		}
		switch match[1] {
		case "~~~":
			lines = append(lines, "      "+match[2])
		case "Warning":
			warnings++
			lines = append(lines, "  Warning: "+match[2])
		default:
			errorCount++
			lines = append(lines, "  Error: "+match[2])
		}
	}
	return strings.Join(lines, "\n"), warnings, errorCount
}

// utf8 converts Latin-1 text, which input files and the program use.
func utf8(text []byte) string {
	var b bytes.Buffer
	for _, c := range text {
		b.WriteRune(rune(c))
	}
	return b.String()
}
