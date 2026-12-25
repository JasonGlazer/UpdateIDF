package converter

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const versions = "1.0.0\n1.0.1\n8.9.0\n9.0.0\n9.1.0\n26.2.0\n"

// fake does what the Transition program does with the files: it changes the version and writes messages.
type fake struct {
	audit string
	err   error
}

func (f *fake) run(folder string, arguments ...string) (string, error) {
	if arguments[0] == "--list" {
		return versions, nil
	}
	if f.err == nil {
		target := strings.TrimSuffix(arguments[2], ".0")
		for _, name := range []string{arguments[0], "in.rvi"} {
			if exists(filepath.Join(folder, name)) {
				os.WriteFile(filepath.Join(folder, name), []byte("Version,"+target+";\n"), 0o644)
			}
		}
	}
	if slices.Contains(arguments, "--save-steps") {
		os.WriteFile(filepath.Join(folder, "in_V9.1.0.idf"), []byte("Version,9.1;\n"), 0o644)
	}
	os.WriteFile(filepath.Join(folder, "Transition.audit"), []byte(f.audit), 0o644)
	return "output", f.err
}

func setup(t *testing.T) (*fake, *Converter, string) {
	f := &fake{}
	c, err := newConverter(f.run)
	if err != nil {
		t.Fatal(err)
	}
	return f, c, write(t, filepath.Join(t.TempDir(), "My Office.idf"), "Version,9.0;\n")
}

func write(t *testing.T, path, text string) string {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func same[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func content(path string) string { data, _ := os.ReadFile(path); return string(data) }

func count(path string) int { entries, _ := os.ReadDir(filepath.Dir(path)); return len(entries) }

func TestReadVersion(t *testing.T) {
	for text, want := range map[string]string{
		"Version,9.0;": "9.0",
		"! Version,1.0;\r\n\r\n  VERSION ,  ! comment\r\n  1.0.1 ; !- Version Identifier\r\n": "1.0.1",
		"##include other.idf\nBuilding,a,b;Version,8.9;":                                      "8.9",
		"Building,Version,9.0;": "",
		"Version,;":             "",
		"Version;":              "",
		"":                      "",
	} {
		got, err := ReadVersion(write(t, filepath.Join(t.TempDir(), "a.idf"), text))
		same(t, text, got, want)
		same(t, text, err, nil)
	}
}

func TestVersions(t *testing.T) {
	_, c, _ := setup(t)
	for text, want := range map[string]string{
		"9": "9.0.0", "9.0": "9.0.0", " 9.0.0": "9.0.0", "9.0.0.001": "9.0.0", "1.0.1": "1.0.1", "99.1": "", "x": "", "": "",
	} {
		same(t, text, c.FullVersion(text), want)
	}
	same(t, "label", Label("26.2.0"), "V26-2")
	same(t, "label", Label("1.0.1"), "V1-0-1")
}

func TestFindInputFiles(t *testing.T) {
	d := t.TempDir()
	one, two := write(t, filepath.Join(d, "b", "one.idf"), ""), write(t, filepath.Join(d, "b", "c", "TWO.IMF"), "")
	three := write(t, filepath.Join(d, "three.idf"), "")
	write(t, filepath.Join(d, "b", "weather.epw"), "")
	list := write(t, filepath.Join(d, "files.lst"), "! comment\r\nthree.idf\r\n\r\nb/one.idf\r\n")
	found := FindInputFiles([]string{filepath.Join(d, "b"), list, three})
	if !slices.Equal(found, []string{two, one, three}) {
		t.Error(found)
	}
}

func TestNewFile(t *testing.T) {
	_, c, idf := setup(t)
	r := c.Convert(idf, Options{Target: "26.2.0"})
	same(t, "status", r.Status, Converted)
	same(t, "output", filepath.Base(r.Output), "My Office_V26-2.idf")
	same(t, "new", content(r.Output), "Version,26.2;\n")
	same(t, "original", content(idf), "Version,9.0;\n")
	r = c.Convert(idf, Options{Target: "26.2.0"}) // does not overwrite the first result
	same(t, "again", filepath.Base(r.Output), "My Office_V26-2 (2).idf")
	same(t, "files", count(idf), 3)
}

func TestReplace(t *testing.T) {
	_, c, idf := setup(t)
	rvi := write(t, strings.Replace(idf, ".idf", ".rvi", 1), "old rvi")
	r := c.Convert(idf, Options{Target: "26.2.0", Replace: true})
	same(t, "output", r.Output, idf)
	same(t, "new", content(idf), "Version,26.2;\n")
	same(t, "backup", filepath.Base(r.Backup), "My Office_V9-0.idf")
	same(t, "backup", content(r.Backup), "Version,9.0;\n")
	same(t, "rvi", content(rvi), "Version,26.2;\n")
	same(t, "rvi backup", content(strings.Replace(r.Backup, ".idf", ".rvi", 1)), "old rvi")
	same(t, "files", count(idf), 4) // nothing temporary is left
	write(t, idf, "Version,9.0; ! another")
	r = c.Convert(idf, Options{Target: "26.2.0", Replace: true})
	same(t, "second backup", filepath.Base(r.Backup), "My Office_V9-0 (2).idf")
}

func TestKeepSteps(t *testing.T) {
	_, c, idf := setup(t)
	r := c.Convert(idf, Options{Target: "26.2.0", KeepSteps: true})
	same(t, "number", len(r.Extra), 1)
	same(t, "step", filepath.Base(r.Extra[0]), "My Office_V9-1.idf")
	same(t, "step", content(r.Extra[0]), "Version,9.1;\n")
}

func TestMessages(t *testing.T) {
	f, c, idf := setup(t)
	f.audit = "Conversion 9.0 => 9.1\r\n Starting\r\nConversion 9.1 => 26.2\r\n" +
		"   ** Warning ** Object=RunPeriod, too short.\r\n   **   ~~~   ** Attempting fill.\r\n"
	r := c.Convert(idf, Options{Target: "26.2.0"})
	same(t, "status", r.Status, Warnings)
	same(t, "text", r.Messages, "Conversion 9.1 => 26.2\n  Warning: Object=RunPeriod, too short.\n      Attempting fill.")
	f.audit += "   ** Severe  ** Error detected\r\n"
	r = c.Convert(idf, Options{Target: "26.2.0"})
	same(t, "status", r.Status, Errors)
	same(t, "errors", r.Errors, 1)
}

func TestNotConverted(t *testing.T) {
	f, c, idf := setup(t)
	same(t, "same", c.Convert(idf, Options{Target: "9.0.0"}).Status, Current)
	same(t, "newer", c.Convert(idf, Options{Target: "8.9.0"}).Status, Current)
	for name, text := range map[string]string{"a.epJSON": "{}", "a.idf": "Building,a;", "b.idf": "Version,99.1;"} {
		r := c.Convert(write(t, filepath.Join(filepath.Dir(idf), name), text), Options{Target: "26.2.0"})
		same(t, name, r.Status, Failed)
	}
	same(t, "missing", c.Convert(idf+"x.idf", Options{Target: "26.2.0"}).Status, Failed)
	f.err = errors.New("exit status 1")
	before := count(idf)
	r := c.Convert(idf, Options{Target: "26.2.0", Replace: true})
	same(t, "status", r.Status, Failed)
	same(t, "text", r.Messages, "output\nexit status 1")
	same(t, "files", count(idf), before)
	same(t, "original", content(idf), "Version,9.0;\n")
}

func TestRealProgram(t *testing.T) {
	program, err := Program()
	if err != nil {
		t.Skip(err)
	}
	c, err := New(program)
	if err != nil {
		t.Fatal(err)
	}
	idf := write(t, filepath.Join(t.TempDir(), "Büro 1.idf"), "Version,1.0;\nBuilding,Test,0,Suburbs,0.04,0.4,FullExterior,25;\n")
	latest := c.Versions[len(c.Versions)-1]
	r := c.Convert(idf, Options{Target: latest})
	v, _ := ReadVersion(r.Output)
	same(t, "version", c.FullVersion(v), latest)
}
