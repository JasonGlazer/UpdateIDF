package converter

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// ProgramVariable names an environment variable with the path of another Transition program to use.
const ProgramVariable = "ENERGYPLUS_TRANSITION_PROGRAM"

// The Transition program for this system is put in the folder "program" before building, see README.md.
//
//go:embed program
var embedded embed.FS

// Program returns the path of the Transition program. The one that is built into this program is first written to a
// folder for temporary data of the user, once for each version of it.
func Program() (string, error) {
	if path := os.Getenv(ProgramVariable); path != "" {
		return path, nil
	}
	name := "Transition"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	data, err := embedded.ReadFile("program/" + name)
	if err != nil {
		return "", errors.New("this was built without the Transition program")
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	folder := filepath.Join(cache, "IDFVersionUpdater", fmt.Sprintf("%x", sha256.Sum256(data))[:16])
	path := filepath.Join(folder, name)
	if there, err := os.ReadFile(path); err == nil && bytes.Equal(there, data) {
		return path, nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	return path, os.WriteFile(path, data, 0o755)
}
