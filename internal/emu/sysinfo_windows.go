//go:build windows

package emu

import (
	"fmt"
	"os/exec"
	"strconv"
	"syscall"
	"unsafe"
)

type memoryStatusEx struct {
	dwLength                uint32
	dwMemoryLoad            uint32
	ullTotalPhys            uint64
	ullAvailPhys            uint64
	ullTotalPageFile        uint64
	ullAvailPageFile        uint64
	ullTotalVirtual         uint64
	ullAvailVirtual         uint64
	ullAvailExtendedVirtual uint64
}

var (
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	procGlobalMemoryStatusEx = kernel32.NewProc("GlobalMemoryStatusEx")

	winHvPlatform      = syscall.NewLazyDLL("WinHvPlatform.dll")
	procWHvGetCap      = winHvPlatform.NewProc("WHvGetCapability")
)

const whvCapabilityCodeHypervisorPresent = 0x00000000

func hostMemoryMB() uint64 {
	var ms memoryStatusEx
	ms.dwLength = uint32(unsafe.Sizeof(ms))
	r, _, _ := procGlobalMemoryStatusEx.Call(uintptr(unsafe.Pointer(&ms)))
	if r == 0 || ms.ullTotalPhys == 0 {
		return 0
	}
	return ms.ullTotalPhys / (1024 * 1024)
}

func checkWHPX() (bool, string) {
	if err := winHvPlatform.Load(); err != nil {
		return false, "WinHvPlatform.dll not available — enable Windows Hypervisor Platform in Windows Features"
	}
	var present uint32
	var written uint32
	hr, _, _ := procWHvGetCap.Call(
		uintptr(whvCapabilityCodeHypervisorPresent),
		uintptr(unsafe.Pointer(&present)),
		uintptr(unsafe.Sizeof(present)),
		uintptr(unsafe.Pointer(&written)),
	)
	if hr != 0 {
		return false, fmt.Sprintf("WHvGetCapability returned 0x%x — enable Windows Hypervisor Platform", uint32(hr))
	}
	if present == 0 {
		return false, "Hypervisor not present — enable Windows Hypervisor Platform and virtualization in BIOS"
	}
	return true, "Windows Hypervisor Platform (WHPX) enabled"
}

func checkHypervisor() PreflightCheck {
	ok, detail := checkWHPX()
	return PreflightCheck{
		ID:       "whpx",
		Label:    "Windows Hypervisor Platform (WHPX)",
		OK:       ok,
		Detail:   detail,
		FixSteps: "1. Enable CPU virtualization (SVM / VT-x) in BIOS.\n2. Open 'Turn Windows features on or off' > check 'Windows Hypervisor Platform' > Reboot.",
	}
}

func configureEmulatorCmd(cmd *exec.Cmd) {}

func killProcessTree(pid int) error {
	if pid <= 0 {
		return nil
	}
	return exec.Command("taskkill", "/F", "/T", "/PID", strconv.Itoa(pid)).Run()
}
