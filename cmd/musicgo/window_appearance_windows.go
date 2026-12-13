package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

// The normal Direct3D surface is opaque. Let Windows clip the real window
// instead of painting transparent UI corners that would appear black.
const mainWindowTransparent = false

const loadLibrarySearchSystem32 = 0x00000800

func configureWindowCorners(win *mygo.Window) {
	if win == nil {
		return
	}
	hwnd := win.NativeHandle()
	if hwnd == 0 {
		return
	}
	dllName, err := syscall.UTF16PtrFromString("dwmapi.dll")
	if err != nil {
		return
	}
	loadLibEx := syscall.NewLazyDLL("kernel32.dll").NewProc("LoadLibraryExW")
	if loadLibEx.Find() != nil {
		return
	}
	mod, _, _ := loadLibEx.Call(uintptr(unsafe.Pointer(dllName)), 0, loadLibrarySearchSystem32)
	if mod == 0 {
		return
	}
	defer syscall.FreeLibrary(syscall.Handle(mod))

	proc, err := syscall.GetProcAddress(syscall.Handle(mod), "DwmSetWindowAttribute")
	if err != nil || proc == 0 {
		return
	}
	const dwmWindowCornerPreference = 33
	preference := uint32(2) // DWMWCP_ROUND; Windows squares maximized windows.
	_, _, _ = syscall.SyscallN(proc, hwnd, dwmWindowCornerPreference,
		uintptr(unsafe.Pointer(&preference)), unsafe.Sizeof(preference))
	runtime.KeepAlive(&preference)
}
