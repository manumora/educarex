package wlan

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"educarex/internal/gtc"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
)

var (
	cfg             = windows.NewLazySystemDLL("eappcfg.dll")
	pXML2Blob       = cfg.NewProc("EapHostPeerConfigXml2Blob")
	pIdentityUI     = cfg.NewProc("EapHostPeerInvokeIdentityUI")
	pCfgFree        = cfg.NewProc("EapHostPeerFreeMemory")
	pCfgFreeErr     = cfg.NewProc("EapHostPeerFreeErrorMemory")
	prx             = windows.NewLazySystemDLL("eappprxy.dll")
	pInit           = prx.NewProc("EapHostPeerInitialize")
	pUninit         = prx.NewProc("EapHostPeerUninitialize")
	pGetIdentity    = prx.NewProc("EapHostPeerGetIdentity")
	pRunFree        = prx.NewProc("EapHostPeerFreeRuntimeMemory")
	pRunFreeErr     = prx.NewProc("EapHostPeerFreeEapError")
	iidDOMNode      = ole.NewGUID("{2933BF80-7B36-11D2-B20E-00C04F983E60}")
	pWideToMulti    = windows.NewLazySystemDLL("kernel32.dll").NewProc("WideCharToMultiByte")
	errNotPersisted = errors.New("Windows no reconoce las credenciales preparadas")
)

const (
	flagNonInteractive = 0x2
	wcNoBestFit        = 0x400
)

// eapError es el comienzo de EAP_ERROR; solo se leen los códigos.
type eapError struct {
	win    uint32
	method MethodType
	reason uint32
}

func eapErr(op string, r uintptr, e *eapError, free *windows.LazyProc) error {
	if e != nil {
		defer free.Call(uintptr(unsafe.Pointer(e)))
	}
	if r == 0 {
		return nil
	}
	if e != nil {
		return fmt.Errorf("%s: %w (EAP win=%d motivo=%#x)", op, syscall.Errno(r), e.win, e.reason)
	}
	return fmt.Errorf("%s: %w", op, syscall.Errno(r))
}

// take copia una salida de EAPHost y la libera, borrándola antes.
func take(p *byte, n uint32, free *windows.LazyProc) []byte {
	if p == nil {
		return nil
	}
	src := unsafe.Slice(p, n)
	out := append([]byte(nil), src...)
	clear(src)
	free.Call(uintptr(unsafe.Pointer(p)))
	return out
}

// configBlob extrae del perfil la configuración EAP y la convierte a binario.
func configBlob(profileXML string) (m MethodType, blob []byte, err error) {
	i, j := strings.Index(profileXML, "<EapHostConfig"), strings.Index(profileXML, "</EapHostConfig>")
	if i < 0 || j < i {
		return m, nil, errors.New("perfil sin EapHostConfig")
	}
	unk, err := oleutil.CreateObject("Msxml2.DOMDocument.6.0")
	if err != nil {
		return m, nil, fmt.Errorf("MSXML: %w", err)
	}
	defer unk.Release()
	disp, err := unk.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return m, nil, fmt.Errorf("MSXML: %w", err)
	}
	defer disp.Release()
	v, err := oleutil.CallMethod(disp, "loadXML", profileXML[i:j+len("</EapHostConfig>")])
	if err != nil {
		return m, nil, fmt.Errorf("loadXML: %w", err)
	}
	if ok, _ := v.Value().(bool); !ok {
		return m, nil, errors.New("loadXML rechazó la configuración EAP")
	}
	node, err := unk.QueryInterface(iidDOMNode)
	if err != nil {
		return m, nil, fmt.Errorf("IXMLDOMNode: %w", err)
	}
	defer node.Release()

	var size uint32
	var out *byte
	var ee *eapError
	r, _, _ := pXML2Blob.Call(0, uintptr(unsafe.Pointer(node)), uintptr(unsafe.Pointer(&size)),
		uintptr(unsafe.Pointer(&out)), uintptr(unsafe.Pointer(&m)), uintptr(unsafe.Pointer(&ee)))
	if err := eapErr("EapHostPeerConfigXml2Blob", r, ee, pCfgFreeErr); err != nil {
		return m, nil, err
	}
	return m, take(out, size, pCfgFree), nil
}

// identityUI abre el diálogo del plugin a través de PEAP y devuelve los datos de
// usuario con el envoltorio que PEAP necesita.
func identityUI(hwnd uintptr, m MethodType, conn []byte) ([]byte, error) {
	var size uint32
	var out *byte
	var ident *uint16
	var ee *eapError
	var reserved uintptr
	r, _, _ := pIdentityUI.Call(0, uintptr(unsafe.Pointer(&m)), 0, hwnd,
		uintptr(len(conn)), uintptr(unsafe.Pointer(&conn[0])), 0, 0,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&out)),
		uintptr(unsafe.Pointer(&ident)), uintptr(unsafe.Pointer(&ee)), uintptr(unsafe.Pointer(&reserved)))
	if ident != nil {
		pCfgFree.Call(uintptr(unsafe.Pointer(ident)))
	}
	if err := eapErr("EapHostPeerInvokeIdentityUI", r, ee, pCfgFreeErr); err != nil {
		return nil, err
	}
	b := take(out, size, pCfgFree)
	if len(b) == 0 {
		return nil, errors.New("EapHostPeerInvokeIdentityUI no devolvió datos")
	}
	return b, nil
}

// accepted pregunta a Windows, sin interfaz, si con estos datos puede
// identificarse sin volver a preguntar al usuario.
func accepted(m MethodType, conn, user []byte) error {
	if r, _, _ := pInit.Call(); r != 0 {
		return fmt.Errorf("EapHostPeerInitialize: %w", syscall.Errno(r))
	}
	defer pUninit.Call()
	var tok, imp windows.Token
	if err := windows.OpenProcessToken(windows.CurrentProcess(), windows.TOKEN_DUPLICATE|windows.TOKEN_QUERY, &tok); err != nil {
		return err
	}
	defer tok.Close()
	if err := windows.DuplicateTokenEx(tok, windows.TOKEN_QUERY|windows.TOKEN_IMPERSONATE|windows.TOKEN_DUPLICATE, nil,
		windows.SecurityImpersonation, windows.TokenImpersonation, &imp); err != nil {
		return err
	}
	defer imp.Close()

	var ui, size uint32
	var out *byte
	var ident *uint16
	var ee *eapError
	var reserved uintptr
	r, _, _ := pGetIdentity.Call(0, flagNonInteractive, uintptr(unsafe.Pointer(&m)),
		uintptr(len(conn)), uintptr(unsafe.Pointer(&conn[0])),
		uintptr(len(user)), uintptr(unsafe.Pointer(&user[0])), uintptr(imp),
		uintptr(unsafe.Pointer(&ui)), uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&out)),
		uintptr(unsafe.Pointer(&ident)), uintptr(unsafe.Pointer(&ee)), uintptr(unsafe.Pointer(&reserved)))
	hasIdent := ident != nil
	if hasIdent {
		pRunFree.Call(uintptr(unsafe.Pointer(ident)))
	}
	clear(take(out, size, pRunFree))
	if err := eapErr("EapHostPeerGetIdentity", r, ee, pRunFreeErr); err != nil {
		return err
	}
	if ui != 0 || !hasIdent {
		return errNotPersisted
	}
	return nil
}

// ansi convierte a la página de códigos del sistema, como hace el plugin, y
// añade el nulo final. Falla si algún carácter no se puede representar.
func ansi(s string) ([]byte, error) {
	w, err := windows.UTF16FromString(s)
	if err != nil {
		return nil, err
	}
	buf := make([]byte, 4*len(w))
	var lossy uint32
	n, _, e := pWideToMulti.Call(0, wcNoBestFit, uintptr(unsafe.Pointer(&w[0])), uintptr(len(w)),
		uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, uintptr(unsafe.Pointer(&lossy)))
	if n == 0 {
		return nil, e
	}
	if lossy != 0 {
		return nil, errors.New("la contraseña o el usuario tienen caracteres no admitidos por el plugin")
	}
	return buf[:n], nil
}

func savedBlock(user, pass string) ([]byte, error) {
	u, err := ansi(user)
	if err != nil {
		return nil, err
	}
	p, err := ansi(pass)
	if err != nil {
		return nil, err
	}
	defer clear(p)
	in := windows.DataBlob{Size: uint32(len(p)), Data: &p[0]}
	var out windows.DataBlob
	if err := windows.CryptProtectData(&in, nil, nil, 0, nil, 0, &out); err != nil {
		return nil, fmt.Errorf("CryptProtectData: %w", err)
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	return gtc.Saved(u[:len(u)-1], unsafe.Slice(out.Data, out.Size))
}

// StoreCredentials guarda las credenciales en el perfil para que Windows no
// vuelva a pedirlas. Un error aquí no es definitivo: al conectar, Windows abrirá
// el diálogo del plugin y Filler lo rellenará.
func (c *Client) StoreCredentials(hwnd uintptr, profileXML, user, pass string, logf func(string, ...any)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED); err != nil {
		var oe *ole.OleError
		if !errors.As(err, &oe) || oe.Code() != 1 { // S_FALSE: ya estaba iniciado
			return fmt.Errorf("COM: %w", err)
		}
	}
	defer ole.CoUninitialize()
	for _, p := range []*windows.LazyProc{pXML2Blob, pIdentityUI, pInit, pGetIdentity} {
		if err := p.Find(); err != nil {
			return err
		}
	}

	m, conn, err := configBlob(profileXML)
	if err != nil {
		return err
	}
	if len(conn) == 0 {
		return errors.New("configuración EAP vacía")
	}
	saved, err := savedBlock(user, pass)
	if err != nil {
		return err
	}
	outer, err := identityUI(hwnd, m, conn)
	if err != nil {
		return err
	}
	defer clear(outer)
	// Solo tamaños y posición: permite diagnosticar el formato sin exponer datos.
	logf("datos PEAP: %d bytes, bloque GTC en %d", len(outer), gtc.Locate(outer, user, pass))
	data, err := gtc.Rewrap(outer, user, pass, saved)
	if err != nil {
		return err
	}
	if err := accepted(m, conn, data); err != nil {
		return err
	}
	return c.SetUserData(m, data)
}
