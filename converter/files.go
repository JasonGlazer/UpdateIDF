package converter

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// IsInputFile tells whether the name is that of an .idf or .imf file.
func IsInputFile(name string) bool {
	extension := strings.ToLower(filepath.Ext(name))
	return extension == ".idf" || extension == ".imf"
}

// ReadVersion returns the text of the Version object of an input file, such as 9.0 or 1.0.1, or a blank if it has none.
func ReadVersion(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	statement := ""
	for text := string(data); text != ""; {
		var line string
		line, text, _ = strings.Cut(text, "\n")
		line, _, _ = strings.Cut(line, "!")
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "##") { // a command of EpMacro
			continue
		}
		for statement += line; ; {
			object, rest, complete := strings.Cut(statement, ";")
			if !complete {
				break
			}
			statement = rest
			fields := strings.Split(object, ",")
			if strings.EqualFold(strings.TrimSpace(fields[0]), "Version") {
				if len(fields) > 1 {
					return strings.TrimSpace(fields[1]), nil
				}
				return "", nil
			}
		}
	}
	return "", nil
}

// FindInputFiles returns the input files among the paths: files as they are, folders and .lst files expanded, each once.
func FindInputFiles(paths []string) (found []string) {
	seen := map[string]bool{}
	add := func(path string) {
		if absolute, err := filepath.Abs(path); err == nil {
			path = absolute
		}
		if key := strings.ToLower(path); !seen[key] {
			seen[key] = true
			found = append(found, path)
		}
	}
	for _, path := range paths {
		info, err := os.Stat(path)
		switch {
		case err == nil && info.IsDir():
			filepath.WalkDir(path, func(name string, entry fs.DirEntry, err error) error {
				if err == nil && !entry.IsDir() && IsInputFile(name) {
					add(name)
				}
				return nil // go on with the other folders if one cannot be read
			})
		case strings.EqualFold(filepath.Ext(path), ".lst"):
			list, _ := os.ReadFile(path)
			for _, line := range strings.Split(utf8(list), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || line[0] == '!' {
					continue
				}
				if !filepath.IsAbs(line) {
					line = filepath.Join(filepath.Dir(path), line)
				}
				add(line)
			}
		default:
			add(path)
		}
	}
	return found
}

var installPatterns = []string{`C:\EnergyPlus*`, "/Applications/EnergyPlus*", "/usr/local/EnergyPlus*"}
var iddVersion = regexp.MustCompile(`!IDD_Version\s+(\S+)`)

// InstalledVersion returns the newest version for which there is an EnergyPlus folder, or a blank.
func (c *Converter) InstalledVersion() string {
	newest := -1
	for _, pattern := range installPatterns {
		folders, _ := filepath.Glob(pattern)
		for _, folder := range folders {
			file, err := os.Open(filepath.Join(folder, "Energy+.idd"))
			if err != nil {
				continue
			}
			start := make([]byte, 100)
			n, _ := file.Read(start)
			file.Close()
			if match := iddVersion.FindStringSubmatch(string(start[:n])); match != nil {
				for i, v := range c.Versions {
					if v == c.FullVersion(match[1]) {
						newest = max(newest, i)
					}
				}
			}
		}
	}
	if newest < 0 {
		return ""
	}
	return c.Versions[newest]
}
