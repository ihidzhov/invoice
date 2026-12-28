package main

import (
	"os/exec"
	"syscall"
)

func separate(command *exec.Cmd) { command.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func showError(message string) {
	// The message is an argument, never part of the script.
	_ = exec.Command("/usr/bin/osascript", "-e", "on run argv", "-e", `display alert "FastInvoice could not start" message (item 1 of argv) as critical`, "-e", "end run", message).Run()
}
