//go:build !windows && !linux

package emu

import (
	"os/exec"
	"runtime"
	"syscall"
)

func hostMemoryMB() uint64 {
	return 0
}

func checkHypervisor() PreflightCheck {
	return PreflightCheck{
		ID:       "hypervisor",
		Label:    "Hardware Virtualization",
		OK:       true,
		Detail:   "Hypervisor check skipped on " + runtime.GOOS,
		FixSteps: "Ensure hardware virtualization is enabled for Android Emulator.",
	}
}

func configureEmulatorCmd(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}

func killProcessTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	if err := syscall.Kill(-pid, syscall.SIGKILL); err == nil {
		return nil
	}
	return syscall.Kill(pid, syscall.SIGKILL)
}
