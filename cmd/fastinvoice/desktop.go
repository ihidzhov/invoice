package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// windowed is set at build time for the Windows release, which has no console.
var windowed string

// fromIcon reports whether a person opened the program with a click, so there
// is no terminal that could show messages.
func fromIcon(executable string, args []string) bool {
	return len(args) == 0 && (windowed != "" || inAppBundle(executable))
}

func inAppBundle(executable string) bool {
	return runtime.GOOS == "darwin" && strings.HasSuffix(filepath.Dir(executable), ".app/Contents/MacOS")
}

// detach starts the server as its own process. macOS does not start an app
// again while it runs; ending this process at once lets every click reach
// FastInvoice, which then opens the browser on the running workspace.
func detach(executable string) error {
	command := exec.Command(executable, "serve")
	command.Env = append(os.Environ(), iconEnv+"=1")
	command.Dir = "/"
	separate(command)
	return command.Start()
}

const iconEnv = "FASTINVOICE_FROM_ICON"
