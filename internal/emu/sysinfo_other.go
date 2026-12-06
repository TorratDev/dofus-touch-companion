//go:build !windows

package emu

import "os"

func hostMemoryMB() uint64 {
	return 0
}

func checkWHPX() (bool, string) {
	return true, "WHPX check skipped (non-Windows)"
}

func killProcessTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	p, err := os.FindProcess(pid)
	if err != nil {
		return err
	}
	return p.Kill()
}
