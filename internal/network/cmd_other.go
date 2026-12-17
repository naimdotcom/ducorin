//go:build !windows

package network

import "os/exec"

func hideConsoleWindow(*exec.Cmd) {}
