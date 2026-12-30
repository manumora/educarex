package plugin

import (
	"os"
	"testing"
)

// Instala de verdad el plugin: solo para máquinas de prueba.
func TestInstall(t *testing.T) {
	if os.Getenv("EDUCAREX_INSTALL_TEST") == "" {
		t.Skip("EDUCAREX_INSTALL_TEST no definido")
	}
	if p, ok := Installed(); ok {
		t.Fatalf("ya instalado: %s", p)
	}
	if err := Install(0, t.TempDir(), t.Logf); err != nil {
		t.Fatal(err)
	}
	p, ok := Installed()
	t.Log(p, ok)
}
