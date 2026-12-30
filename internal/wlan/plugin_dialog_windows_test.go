package wlan

import (
	"os"
	"testing"
	"time"
	"unsafe"

	"educarex/internal/gtc"

	"golang.org/x/sys/windows"
)

// Prueba contra la DLL real de Aruba: el diálogo se rellena solo, y el bloque
// que generamos se reconoce como credenciales guardadas.
// EAPGTC_DLL debe apuntar a eap-gtc.dll.
func TestRealPlugin(t *testing.T) {
	path := os.Getenv("EAPGTC_DLL")
	if path == "" {
		t.Skip("EAPGTC_DLL no definido")
	}
	getIdentity := windows.NewLazyDLL(path).NewProc("RasEapGetIdentity")
	const user, pass = "usuario.prueba", "Clavé-123"
	call := func(flags uint32, in []byte) (uintptr, []byte, string) {
		var pin uintptr
		if len(in) > 0 {
			pin = uintptr(unsafe.Pointer(&in[0]))
		}
		var out *byte
		var size uint32
		var ident *uint16
		r, _, _ := getIdentity.Call(6, 0, uintptr(flags), 0, 0, 0, 0, pin, uintptr(len(in)),
			uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&ident)))
		if r != 0 {
			return r, nil, ""
		}
		return 0, append([]byte(nil), unsafe.Slice(out, size)...), windows.UTF16PtrToString(ident)
	}

	f := StartFiller(user, pass, t.Logf)
	defer f.Stop()
	type res struct {
		r  uintptr
		b  []byte
		id string
	}
	ch := make(chan res, 1)
	go func() { r, b, id := call(0, nil); ch <- res{r, b, id} }()
	var got res
	select {
	case got = <-ch:
	case <-time.After(20 * time.Second):
		t.Fatal("el diálogo no se rellenó")
	}
	if got.r != 0 || len(got.b) != gtc.DialogSize || got.id != user || gtc.Locate(got.b, user, pass) != 0 {
		t.Fatalf("r=%d len=%#x id=%q pos=%d", got.r, len(got.b), got.id, gtc.Locate(got.b, user, pass))
	}

	// El bloque del diálogo no vale como credencial guardada (703).
	if r, _, _ := call(flagNonInteractive, got.b); r != 703 {
		t.Fatalf("bloque del diálogo: r=%d, se esperaba 703", r)
	}
	saved, err := savedBlock(user, pass)
	if err != nil {
		t.Fatal(err)
	}
	if r, b, id := call(flagNonInteractive, saved); r != 0 || len(b) != gtc.SavedSize || id != user {
		t.Fatalf("bloque guardado: r=%d len=%#x id=%q", r, len(b), id)
	}

	// Un segundo diálogo en la misma fase significa credenciales rechazadas.
	go func() { r, b, id := call(0, nil); ch <- res{r, b, id} }()
	select {
	case <-f.Rejected:
	case <-time.After(20 * time.Second):
		t.Fatal("no se detectó el rechazo")
	}
	if got = <-ch; got.r != uintptr(windows.ERROR_CANCELLED) {
		t.Fatalf("r=%d, se esperaba cancelado", got.r)
	}
}
