package converter

import (
	"os/exec"
	"syscall"
)

// hideWindow keeps Windows from showing a console window for the program, by giving it no console at all. With a hidden
// console (CREATE_NO_WINDOW or HideWindow) the output of a program built with gcc was sometimes empty.
func hideWindow(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: 0x00000008} // DETACHED_PROCESS
}
