//go:build !windows

package app

import "os/exec"

func hideExecWindow(cmd *exec.Cmd) {}
