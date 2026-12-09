//go:build linux

package emu

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func hostMemoryMB() uint64 {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return 0
	}
	return parseMeminfoMB(string(raw))
}

func parseMeminfoMB(data string) uint64 {
	for line := range strings.SplitSeq(data, "\n") {
		if !strings.HasPrefix(line, "MemTotal:") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			if kb, err := strconv.ParseUint(fields[1], 10, 64); err == nil {
				return kb / 1024
			}
		}
		break
	}
	return 0
}

func checkHypervisor() PreflightCheck {
	const fixSteps = "1. Enable CPU virtualization (VT-x / AMD-V) in BIOS.\n2. Install qemu-kvm and add your user to the kvm group:\n   sudo usermod -aG kvm $USER\n3. Log out and log back in."

	if _, err := os.Stat("/dev/kvm"); err != nil {
		detail := "/dev/kvm not found — enable CPU virtualization (VT-x / AMD-V) and load the kvm kernel module"
		if !os.IsNotExist(err) {
			detail = "/dev/kvm unavailable: " + err.Error()
		}
		return PreflightCheck{
			ID:       "kvm",
			Label:    "KVM Hardware Acceleration (/dev/kvm)",
			OK:       false,
			Detail:   detail,
			FixSteps: fixSteps,
		}
	}

	f, err := os.OpenFile("/dev/kvm", os.O_RDWR, 0)
	if err != nil {
		detail := "/dev/kvm is not accessible: " + err.Error()
		if errors.Is(err, os.ErrPermission) {
			detail = "/dev/kvm permission denied — add your user to the kvm group and re-login"
		}
		return PreflightCheck{
			ID:       "kvm",
			Label:    "KVM Hardware Acceleration (/dev/kvm)",
			OK:       false,
			Detail:   detail,
			FixSteps: fixSteps,
		}
	}
	_ = f.Close()

	return PreflightCheck{
		ID:       "kvm",
		Label:    "KVM Hardware Acceleration (/dev/kvm)",
		OK:       true,
		Detail:   "KVM hardware acceleration (/dev/kvm) available",
		FixSteps: fixSteps,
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
