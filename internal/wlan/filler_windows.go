package wlan

import (
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Identificadores del diálogo "Enter Credentials" de eap-gtc.dll.
const (
	dialogTitle = "Enter Credentials"
	idOK        = 1
	idCancel    = 2
	idUser      = 1087
	idPass      = 1088
	idDomain    = 1089

	wmSetText        = 0x0C
	wmCommand        = 0x111
	smtoAbortIfHung  = 0x2
	fillTimeoutMilli = 2000
)

var (
	user32       = windows.NewLazySystemDLL("user32.dll")
	pFindWindow  = user32.NewProc("FindWindowExW")
	pGetDlgItem  = user32.NewProc("GetDlgItem")
	pSendTimeout = user32.NewProc("SendMessageTimeoutW")
	pPostMessage = user32.NewProc("PostMessageW")
	pIsVisible   = user32.NewProc("IsWindowVisible")
)

// Filler rellena el diálogo del plugin con lo que el usuario ya ha escrito.
type Filler struct {
	// Rejected se cierra si el diálogo reaparece en la misma conexión, señal de
	// que la red no ha aceptado las credenciales.
	Rejected chan struct{}

	fills atomic.Int32
	stop  chan struct{}
	done  chan struct{}
}

// StartFiller vigila hasta que se llame a Stop.
func StartFiller(user, pass string, logf func(string, ...any)) *Filler {
	f := &Filler{Rejected: make(chan struct{}), stop: make(chan struct{}), done: make(chan struct{})}
	go func() {
		defer close(f.done)
		tick := time.NewTicker(100 * time.Millisecond)
		defer tick.Stop()
		seen := map[uintptr]bool{}
		rejected := false
		for {
			select {
			case <-f.stop:
				return
			case <-tick.C:
			}
			h := findDialog(seen)
			if h == 0 {
				continue
			}
			seen[h] = true
			if f.fills.Add(1) > 1 {
				logf("el plugin vuelve a pedir credenciales")
				pPostMessage.Call(h, wmCommand, idCancel, 0)
				if !rejected {
					rejected = true
					close(f.Rejected)
				}
				continue
			}
			ok := setText(h, idUser, user) && setText(h, idPass, pass) && setText(h, idDomain, "")
			logf("diálogo del plugin detectado, rellenado: %t", ok)
			if ok {
				pPostMessage.Call(h, wmCommand, idOK, 0)
			}
			// Si no se pudo rellenar, queda abierto para que lo haga el usuario.
		}
	}()
	return f
}

// Reset empieza una fase nueva: el siguiente diálogo es legítimo.
func (f *Filler) Reset() { f.fills.Store(0) }

func (f *Filler) Stop() { close(f.stop); <-f.done }

func findDialog(seen map[uintptr]bool) uintptr {
	class, _ := windows.UTF16PtrFromString("#32770")
	title, _ := windows.UTF16PtrFromString(dialogTitle)
	var h uintptr
	for {
		h, _, _ = pFindWindow.Call(0, h, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)))
		if h == 0 {
			return 0
		}
		if vis, _, _ := pIsVisible.Call(h); vis == 0 || seen[h] {
			continue
		}
		all := true
		for _, id := range []uintptr{idOK, idUser, idPass, idDomain} {
			if c, _, _ := pGetDlgItem.Call(h, id); c == 0 {
				all = false
			}
		}
		if all {
			return h
		}
	}
}

func setText(h, id uintptr, s string) bool {
	c, _, _ := pGetDlgItem.Call(h, id)
	p, err := syscall.UTF16PtrFromString(s)
	if c == 0 || err != nil {
		return false
	}
	var res uintptr
	r, _, _ := pSendTimeout.Call(c, wmSetText, 0, uintptr(unsafe.Pointer(p)), smtoAbortIfHung,
		fillTimeoutMilli, uintptr(unsafe.Pointer(&res)))
	return r != 0 && res != 0
}
