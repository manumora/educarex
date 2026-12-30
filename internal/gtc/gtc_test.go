package gtc

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func dialog(user, pass string) []byte {
	b := make([]byte, DialogSize)
	copy(b, wide(user))
	copy(b[dialogPassOff:], wide(pass))
	return b
}

func TestSavedLayout(t *testing.T) {
	b, err := Saved([]byte("ana"), []byte{1, 2, 3})
	if err != nil || len(b) != 0x308 || b[3] != 0 {
		t.Fatal(err, len(b))
	}
	if binary.LittleEndian.Uint32(b[0x104:]) != 3 || !bytes.Equal(b[0x108:0x10c], []byte{1, 2, 3, 0}) {
		t.Fatal("disposición incorrecta")
	}
	if _, err := Saved(nil, make([]byte, 0x201)); err != ErrTooLong {
		t.Fatal("debe rechazar cifrados largos")
	}
	if _, err := Saved(make([]byte, 257), nil); err != ErrTooLong {
		t.Fatal("debe rechazar usuarios largos")
	}
}

func TestRewrap(t *testing.T) {
	saved, _ := Saved([]byte("ana"), []byte{9})
	hdr := make([]byte, 16)
	total := 16 + DialogSize
	binary.LittleEndian.PutUint32(hdr[4:], uint32(total))
	binary.LittleEndian.PutUint32(hdr[12:], DialogSize)
	outer := append(append([]byte{}, hdr...), dialog("ana", "clavé")...)

	out, err := Rewrap(outer, "ana", "clavé", saved)
	if err != nil {
		t.Fatal(err)
	}
	if len(out) != 16+SavedSize || binary.LittleEndian.Uint32(out[4:]) != uint32(len(out)) ||
		binary.LittleEndian.Uint32(out[12:]) != SavedSize || !bytes.Equal(out[16:], saved) {
		t.Fatal("conversión incorrecta")
	}
	if bytes.Contains(out[:cap(out)], wide("clavé")) {
		t.Fatal("la contraseña en claro sigue en el resultado")
	}
	// Formatos dudosos: contraseña distinta, sin longitud interna, datos detrás.
	if _, err := Rewrap(outer, "ana", "otra", saved); err != ErrFormat {
		t.Error("contraseña distinta")
	}
	bad := append([]byte{}, outer...)
	bad[12] = 0
	if _, err := Rewrap(bad, "ana", "clavé", saved); err != ErrFormat {
		t.Error("sin longitud interna")
	}
	if _, err := Rewrap(append(outer, 0, 0), "ana", "clavé", saved); err != ErrFormat {
		t.Error("datos detrás")
	}
}
