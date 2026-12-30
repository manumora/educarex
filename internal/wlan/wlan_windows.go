// Package wlan crea el perfil de la red y conecta mediante la API de Windows.
package wlan

import (
	"errors"
	"fmt"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	Profile = "educarex"

	profileUser       = 0x2
	notifyACM         = 0x8
	acmComplete       = 10
	acmAttemptFail    = 11
	opcodeRadioState  = 4
	radioOff          = 2
	connModeProfile   = 0
	bssInfrastructure = 1
)

var (
	ErrNoAdapter = errors.New("no hay adaptador wifi")
	ErrRadioOff  = errors.New("wifi apagada")
	ErrTimeout   = errors.New("tiempo agotado")

	api                   = windows.NewLazySystemDLL("wlanapi.dll")
	pOpen                 = api.NewProc("WlanOpenHandle")
	pClose                = api.NewProc("WlanCloseHandle")
	pEnum                 = api.NewProc("WlanEnumInterfaces")
	pFree                 = api.NewProc("WlanFreeMemory")
	pQuery                = api.NewProc("WlanQueryInterface")
	pSetProfile           = api.NewProc("WlanSetProfile")
	pDeleteProfile        = api.NewProc("WlanDeleteProfile")
	pSetProfileEapUser    = api.NewProc("WlanSetProfileEapUserData")
	pConnect              = api.NewProc("WlanConnect")
	pRegisterNotification = api.NewProc("WlanRegisterNotification")
	pReasonString         = api.NewProc("WlanReasonCodeToString")
)

type interfaceInfo struct {
	guid  windows.GUID
	desc  [256]uint16
	state uint32
}

type interfaceList struct {
	count, index uint32
	first        interfaceInfo
}

type phyRadioState struct{ index, software, hardware uint32 }

type radioState struct {
	count uint32
	phys  [64]phyRadioState
}

type connectionParameters struct {
	mode    uint32
	profile *uint16
	ssid    uintptr
	bssids  uintptr
	bssType uint32
	flags   uint32
}

type notificationData struct {
	source, code uint32
	guid         windows.GUID
	size         uint32
	data         *connectionNotification
}

type connectionNotification struct {
	mode     uint32
	profile  [256]uint16
	ssidLen  uint32
	ssid     [32]byte
	bssType  uint32
	security uint32
	reason   uint32
	flags    uint32
}

// Comprobaciones en compilación de la disposición de memoria en 64 bits.
var (
	_ [532 - unsafe.Sizeof(interfaceInfo{})]byte
	_ [unsafe.Sizeof(interfaceInfo{}) - 532]byte
	_ [560 - unsafe.Offsetof(connectionNotification{}.reason)]byte
	_ [unsafe.Offsetof(connectionNotification{}.reason) - 560]byte
	_ [32 - unsafe.Offsetof(notificationData{}.data)]byte
	_ [unsafe.Offsetof(notificationData{}.data) - 32]byte
	_ [40 - unsafe.Sizeof(connectionParameters{})]byte
	_ [unsafe.Sizeof(connectionParameters{}) - 40]byte
	_ [16 - unsafe.Sizeof(MethodType{})]byte
	_ [unsafe.Sizeof(MethodType{}) - 16]byte
)

// MethodType es EAP_METHOD_TYPE. En x64 se pasa por puntero, ya que ocupa 16 bytes.
type MethodType struct {
	Type       byte
	VendorID   uint32
	VendorType uint32
	AuthorID   uint32
}

type event struct {
	guid   windows.GUID
	code   uint32
	reason uint32
}

var (
	events   = make(chan event, 64)
	callback = syscall.NewCallback(onNotification)
)

func onNotification(n *notificationData, _ uintptr) uintptr {
	if n == nil || n.source != notifyACM || (n.code != acmComplete && n.code != acmAttemptFail) {
		return 0
	}
	if n.data == nil || uintptr(n.size) < unsafe.Offsetof(n.data.flags) ||
		windows.UTF16ToString(n.data.profile[:]) != Profile {
		return 0
	}
	select {
	case events <- event{n.guid, n.code, n.data.reason}:
	default:
	}
	return 0
}

func check(op string, r uintptr) error {
	if r == 0 {
		return nil
	}
	return fmt.Errorf("%s: %w", op, syscall.Errno(r))
}

// Client es una sesión con el servicio wifi sobre un adaptador.
type Client struct {
	h    windows.Handle
	guid windows.GUID
	Desc string
}

// Open abre la sesión y elige un adaptador con la radio encendida.
func Open() (*Client, error) {
	if err := api.Load(); err != nil {
		return nil, ErrNoAdapter
	}
	c := &Client{}
	var ver uint32
	r, _, _ := pOpen.Call(2, 0, uintptr(unsafe.Pointer(&ver)), uintptr(unsafe.Pointer(&c.h)))
	if err := check("WlanOpenHandle", r); err != nil {
		return nil, err
	}
	var list *interfaceList
	r, _, _ = pEnum.Call(uintptr(c.h), 0, uintptr(unsafe.Pointer(&list)))
	if err := check("WlanEnumInterfaces", r); err != nil {
		c.Close()
		return nil, err
	}
	defer pFree.Call(uintptr(unsafe.Pointer(list)))
	if list == nil || list.count == 0 {
		c.Close()
		return nil, ErrNoAdapter
	}
	for _, i := range unsafe.Slice(&list.first, list.count) {
		c.guid, c.Desc = i.guid, windows.UTF16ToString(i.desc[:])
		if c.radioOn() {
			r, _, _ = pRegisterNotification.Call(uintptr(c.h), notifyACM, 0, callback, 0, 0, 0)
			if err := check("WlanRegisterNotification", r); err != nil {
				c.Close()
				return nil, err
			}
			return c, nil
		}
	}
	c.Close()
	return nil, ErrRadioOff
}

func (c *Client) Close() { pClose.Call(uintptr(c.h), 0) }

// radioOn devuelve true también si no se puede averiguar.
func (c *Client) radioOn() bool {
	var size uint32
	var st *radioState
	r, _, _ := pQuery.Call(uintptr(c.h), uintptr(unsafe.Pointer(&c.guid)), opcodeRadioState, 0,
		uintptr(unsafe.Pointer(&size)), uintptr(unsafe.Pointer(&st)), 0)
	if r != 0 || st == nil {
		return true
	}
	defer pFree.Call(uintptr(unsafe.Pointer(st)))
	if st.count == 0 || st.count > uint32(len(st.phys)) {
		return true
	}
	for _, p := range st.phys[:st.count] {
		if p.software != radioOff && p.hardware != radioOff {
			return true
		}
	}
	return false
}

// SetProfile crea o actualiza el perfil para el usuario actual. Si existe uno
// para todos los usuarios (script antiguo o alta manual), Windows no permite
// convertirlo: se borra primero, y deleteElevated se usa solo si falta permiso.
func (c *Client) SetProfile(xml string, deleteElevated func() error) error {
	err := c.setProfile(xml)
	if !errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return err
	}
	name, _ := windows.UTF16PtrFromString(Profile)
	r, _, _ := pDeleteProfile.Call(uintptr(c.h), uintptr(unsafe.Pointer(&c.guid)), uintptr(unsafe.Pointer(name)), 0)
	if derr := check("WlanDeleteProfile", r); errors.Is(derr, windows.ERROR_ACCESS_DENIED) {
		if err := deleteElevated(); err != nil {
			return err
		}
	} else if derr != nil {
		return derr
	}
	return c.setProfile(xml)
}

func (c *Client) setProfile(xml string) error {
	x, err := windows.UTF16PtrFromString(xml)
	if err != nil {
		return err
	}
	var reason uint32
	r, _, _ := pSetProfile.Call(uintptr(c.h), uintptr(unsafe.Pointer(&c.guid)), profileUser,
		uintptr(unsafe.Pointer(x)), 0, 1, 0, uintptr(unsafe.Pointer(&reason)))
	if err := check("WlanSetProfile", r); err != nil {
		return fmt.Errorf("%w (motivo %#x: %s)", err, reason, ReasonText(reason))
	}
	return nil
}

// SetUserData guarda en el perfil las credenciales ya preparadas.
func (c *Client) SetUserData(m MethodType, data []byte) error {
	name, _ := windows.UTF16PtrFromString(Profile)
	r, _, _ := pSetProfileEapUser.Call(uintptr(c.h), uintptr(unsafe.Pointer(&c.guid)),
		uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&m)), 0,
		uintptr(len(data)), uintptr(unsafe.Pointer(&data[0])), 0)
	return check("WlanSetProfileEapUserData", r)
}

// Connect pide la conexión y espera el resultado. Devuelve el motivo de Windows
// si falla. abort permite cortar la espera desde fuera.
func (c *Client) Connect(timeout time.Duration, abort <-chan struct{}, logf func(string, ...any)) (uint32, error) {
	for len(events) > 0 {
		<-events
	}
	name, _ := windows.UTF16PtrFromString(Profile)
	p := connectionParameters{mode: connModeProfile, profile: name, bssType: bssInfrastructure}
	r, _, _ := pConnect.Call(uintptr(c.h), uintptr(unsafe.Pointer(&c.guid)), uintptr(unsafe.Pointer(&p)), 0)
	if err := check("WlanConnect", r); err != nil {
		return 0, err
	}
	var last uint32
	t := time.NewTimer(timeout)
	defer t.Stop()
	for {
		select {
		case <-abort:
			return last, ErrTimeout
		case <-t.C:
			return last, ErrTimeout
		case e := <-events:
			if e.guid != c.guid {
				continue
			}
			logf("evento wifi %d, motivo %#x: %s", e.code, e.reason, ReasonText(e.reason))
			if e.reason != 0 {
				last = e.reason
			}
			if e.code == acmComplete {
				if e.reason == 0 {
					return 0, nil
				}
				return e.reason, errors.New("conexión rechazada")
			}
		}
	}
}

// ReasonText devuelve la descripción de Windows para el registro.
func ReasonText(code uint32) string {
	var buf [512]uint16
	if r, _, _ := pReasonString.Call(uintptr(code), uintptr(len(buf)), uintptr(unsafe.Pointer(&buf[0])), 0); r != 0 {
		return "?"
	}
	return windows.UTF16ToString(buf[:])
}
