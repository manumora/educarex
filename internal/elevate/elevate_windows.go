// Package elevate ejecuta programas del sistema pidiendo permiso de administrador.
package elevate

import (
	"errors"
	"path/filepath"
	"runtime"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ErrCancelled indica que el usuario rechazó el aviso de control de cuentas.
var ErrCancelled = errors.New("permiso de administrador rechazado")

// ErrTimeout indica que el programa elevado no terminó a tiempo.
var ErrTimeout = errors.New("el programa elevado no ha terminado a tiempo")

// maxWait evita que la ventana quede bloqueada para siempre.
const maxWait = 5 * time.Minute

type shellExecuteInfo struct {
	size     uint32
	mask     uint32
	hwnd     uintptr
	verb     *uint16
	file     *uint16
	params   *uint16
	dir      *uint16
	show     int32
	instApp  uintptr
	idList   uintptr
	class    *uint16
	keyClass uintptr
	hotKey   uint32
	icon     uintptr
	process  windows.Handle
}

const (
	seeMaskNoCloseProcess = 0x40
	seeMaskNoAsync        = 0x100
	seeMaskFlagNoUI       = 0x400
)

var shellExecuteEx = windows.NewLazySystemDLL("shell32.dll").NewProc("ShellExecuteExW")

// Run lanza un ejecutable de System32 como administrador, espera a que termine
// y devuelve su código de salida.
func Run(hwnd uintptr, exe, params string) (uint32, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	sys, err := windows.GetSystemDirectory()
	if err != nil {
		return 0, err
	}
	verb, _ := windows.UTF16PtrFromString("runas")
	file, err := windows.UTF16PtrFromString(filepath.Join(sys, exe))
	if err != nil {
		return 0, err
	}
	args, err := windows.UTF16PtrFromString(params)
	if err != nil {
		return 0, err
	}
	info := shellExecuteInfo{mask: seeMaskNoCloseProcess | seeMaskNoAsync | seeMaskFlagNoUI,
		hwnd: hwnd, verb: verb, file: file, params: args, show: windows.SW_HIDE}
	info.size = uint32(unsafe.Sizeof(info))
	if r, _, e := shellExecuteEx.Call(uintptr(unsafe.Pointer(&info))); r == 0 {
		if errors.Is(e, windows.ERROR_CANCELLED) {
			return 0, ErrCancelled
		}
		return 0, e
	}
	if info.process == 0 {
		return 0, errors.New("Windows no devolvió el proceso elevado")
	}
	defer windows.CloseHandle(info.process)
	ev, err := windows.WaitForSingleObject(info.process, uint32(maxWait.Milliseconds()))
	if err != nil {
		return 0, err
	}
	if ev == uint32(windows.WAIT_TIMEOUT) {
		return 0, ErrTimeout
	}
	var code uint32
	err = windows.GetExitCodeProcess(info.process, &code)
	return code, err
}
