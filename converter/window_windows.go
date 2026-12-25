package converter

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps Windows from showing a console window for the program.
func hideWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x08000000} // CREATE_NO_WINDOW
}
