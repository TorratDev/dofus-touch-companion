//go:build !windows && !linux

package main

import "errors"

func copyPNGToClipboard(path string) error {
	return errors.New("clipboard image copy is only supported on Windows")
}
