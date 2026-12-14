//go:build !unix

package local

import "os/exec"

func configureCancellation(_ *exec.Cmd) {}
