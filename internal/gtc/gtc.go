// Package gtc conoce los formatos de credenciales del plugin EAP-GTC de Aruba
// (eap-gtc.dll 2.5.0.0), obtenidos analizando la DLL.
//
// El plugin usa dos bloques distintos:
//   - DialogSize: lo que devuelve su diálogo, con la contraseña en claro. No lo
//     reconoce como credenciales guardadas y volvería a preguntar.
//   - SavedSize: lo que guarda tras una conexión correcta, con la contraseña
//     cifrada con DPAPI para el usuario actual.
package gtc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"unicode/utf16"
)

const (
	DialogSize = 0xA18
	SavedSize  = 0x308
	MaxLen     = 256 // caracteres, sin contar el nulo final

	dialogPassOff = 0x202
	savedLenOff   = 0x104
	savedEncOff   = 0x108
	savedEncMax   = 0x200
)

var (
	ErrTooLong = errors.New("credenciales demasiado largas")
	ErrFormat  = errors.New("formato de credenciales de PEAP no reconocido")
)

// Saved crea el bloque de credenciales guardadas. userACP es el usuario en la
// página de códigos ANSI y encPass el resultado de CryptProtectData sobre la
// contraseña ANSI terminada en nulo.
func Saved(userACP, encPass []byte) ([]byte, error) {
	if len(userACP) > MaxLen || len(encPass) > savedEncMax {
		return nil, ErrTooLong
	}
	b := make([]byte, SavedSize)
	copy(b, userACP)
	binary.LittleEndian.PutUint32(b[savedLenOff:], uint32(len(encPass)))
	copy(b[savedEncOff:], encPass)
	return b, nil
}

func wide(s string) []byte {
	var b []byte
	for _, u := range utf16.Encode([]rune(s + "\x00")) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return b
}

// Locate busca el bloque del diálogo dentro de los datos de PEAP y devuelve su
// posición, o -1.
func Locate(outer []byte, user, pass string) int {
	u, p := wide(user), wide(pass)
	for i := 0; i+DialogSize <= len(outer); i++ {
		if bytes.HasPrefix(outer[i:], u) && bytes.HasPrefix(outer[i+dialogPassOff:], p) {
			return i
		}
	}
	return -1
}

// Rewrap sustituye, dentro de los datos de usuario de PEAP, el bloque del
// diálogo por el bloque guardado, ajustando las longitudes. El formato externo
// no está documentado, así que ante cualquier duda devuelve ErrFormat. El
// resultado debe validarse con EapHostPeerGetIdentity antes de usarlo.
func Rewrap(outer []byte, user, pass string, saved []byte) ([]byte, error) {
	at := Locate(outer, user, pass)
	if at < 4 || len(saved) != SavedSize || at+DialogSize != len(outer) {
		return nil, ErrFormat
	}
	newLen := at + SavedSize
	// Se conserva la capacidad original, a cero: si quedase una longitud sin
	// ajustar, la lectura seguiría dentro de nuestra memoria.
	out := make([]byte, len(outer))
	copy(out, outer[:at])
	copy(out[at:], saved)
	inner := 0
	for i := 0; i+4 <= at; i += 4 {
		switch binary.LittleEndian.Uint32(outer[i:]) {
		case DialogSize:
			binary.LittleEndian.PutUint32(out[i:], SavedSize)
			inner++
		case uint32(len(outer)):
			binary.LittleEndian.PutUint32(out[i:], uint32(newLen))
		}
	}
	if inner != 1 {
		return nil, ErrFormat
	}
	return out[:newLen], nil
}
