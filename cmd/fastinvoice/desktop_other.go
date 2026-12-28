//go:build !darwin && !windows

package main

import "os/exec"

func separate(*exec.Cmd) {}

func showError(string) {}
