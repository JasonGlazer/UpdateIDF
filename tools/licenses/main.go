// This tool writes LICENSE-libraries.txt, with the licenses of everything that is built into the program. Run it after
// the libraries in go.mod change:
//
//	go run ./tools/licenses
//
// The licenses of the Go libraries are found by themselves. Others are in the folder extra.
package main

import (
	"bytes"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	licenseFile = regexp.MustCompile(`(?i)^(licen[sc]e|copying|notice)[^/]*$`)
	notIncluded = map[string]bool{"testdata": true, "cmd": true}
	line        = strings.Repeat("=", 80)
)

func main() {
	log.SetFlags(0)
	var titles []string
	names := map[string][]string{} // the names for each text, because some libraries have the same license text
	add := func(name, path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			log.Fatal(err)
		}
		text := clean(data)
		if names[text] == nil {
			titles = append(titles, text)
		}
		names[text] = append(names[text], name)
	}

	add("Go", filepath.Join(output(nil, "env", "GOROOT"), "LICENSE"))
	done := map[string]bool{}
	for _, system := range []string{"windows", "linux", "darwin"} {
		list := output([]string{"GOOS=" + system, "CGO_ENABLED=1"}, "list", "-deps", "-f",
			"{{with .Module}}{{if not .Main}}{{.Path}} {{.Dir}}{{end}}{{end}}", ".")
		for _, module := range strings.Split(list, "\n") {
			name, folder, ok := strings.Cut(strings.TrimSpace(module), " ")
			if !ok || done[name] {
				continue
			}
			done[name] = true
			found := false
			filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
				if err != nil {
					log.Fatal(err)
				}
				if entry.IsDir() && notIncluded[entry.Name()] {
					return filepath.SkipDir
				}
				if entry.IsDir() || !licenseFile.MatchString(entry.Name()) || filepath.Ext(path) == ".go" {
					return nil
				}
				found = true
				title := name
				if part, _ := filepath.Rel(folder, path); part != entry.Name() {
					title += " (" + filepath.ToSlash(part) + ")"
				}
				add(title, path)
				return nil
			})
			if !found {
				log.Fatal(name, " has no license file")
			}
		}
	}
	extra, _ := filepath.Glob("tools/licenses/extra/*.txt")
	for _, path := range extra {
		add(strings.TrimSuffix(filepath.Base(path), ".txt"), path)
	}

	var b strings.Builder
	b.WriteString("Licenses of the libraries that are built into UpdateIDF. This file is written by tools/licenses.\n")
	for _, text := range titles {
		b.WriteString("\n" + line + "\n" + strings.Join(names[text], "\n") + "\n" + line + "\n\n" + text + "\n")
	}
	if err := os.WriteFile("LICENSE-libraries.txt", []byte(b.String()), 0o644); err != nil {
		log.Fatal(err)
	}
}

func output(environment []string, arguments ...string) string {
	command := exec.Command("go", arguments...)
	command.Env = append(os.Environ(), environment...)
	command.Stderr = os.Stderr
	out, err := command.Output()
	if err != nil {
		log.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

// clean makes a text UTF-8 with the same line ends everywhere.
func clean(data []byte) string {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	text := string(data)
	if !utf8.Valid(data) {
		var b strings.Builder
		for _, c := range data {
			b.WriteRune(rune(c))
		}
		text = b.String()
	}
	text = strings.ReplaceAll(text, "\uFFFD", "-") // damaged dashes in the license of the Noto fonts
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	return strings.Trim(text, "\n")
}
