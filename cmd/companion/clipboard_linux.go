//go:build linux

package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
)

func copyPNGToClipboard(path string) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if wl, err := exec.LookPath("wl-copy"); err == nil {
			return runWlCopy(wl, raw)
		}
	}

	if xclip, err := exec.LookPath("xclip"); err == nil {
		// xclip forks into the background to serve the X11 selection; keep pipes
		// nil so Start/Wait does not block waiting for the background child.
		cmd := exec.Command(xclip, "-selection", "clipboard", "-t", "image/png", "-i", path)
		cmd.Stdin = nil
		cmd.Stdout = nil
		cmd.Stderr = nil
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("xclip failed: %w", err)
		}
		return nil
	}

	if wl, err := exec.LookPath("wl-copy"); err == nil {
		return runWlCopy(wl, raw)
	}

	return errors.New("clipboard image copy requires wl-copy (Wayland) or xclip (X11)")
}

func runWlCopy(wlPath string, raw []byte) error {
	cmd := exec.Command(wlPath, "--type", "image/png")
	cmd.Stdin = bytes.NewReader(raw)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("wl-copy failed: %w (%s)", err, bytes.TrimSpace(out))
	}
	return nil
}
