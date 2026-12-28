package main

import (
	"runtime"
	"testing"
)

func TestFromIcon(t *testing.T) {
	const app = "/Applications/FastInvoice.app/Contents/MacOS/fastinvoice"
	mac := runtime.GOOS == "darwin"
	if got := fromIcon(app, nil); got != mac {
		t.Errorf("app without arguments: got %v, want %v", got, mac)
	}
	if fromIcon(app, []string{"mcp"}) {
		t.Error("an AI client that starts the app program must get the command line")
	}
	if fromIcon("/usr/local/bin/fastinvoice", nil) {
		t.Error("a program outside an app belongs to a terminal")
	}
	windowed = "1"
	defer func() { windowed = "" }()
	if !fromIcon(`C:\Downloads\fastinvoice.exe`, nil) || fromIcon(`C:\Downloads\fastinvoice.exe`, []string{"mcp"}) {
		t.Error("the Windows release must treat only a start without arguments as a click")
	}
}
