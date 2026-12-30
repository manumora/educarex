// Package plugin instala el plugin EAP-GTC de Aruba.
package plugin

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"educarex/assets"
	"educarex/internal/elevate"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

var ErrBusy = errors.New("hay otra instalación en curso")

// Installed indica si hay un plugin para EAP tipo 6 (GTC) registrado y presente.
func Installed() (string, bool) {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE,
		`SYSTEM\CurrentControlSet\Services\RasMan\PPP\EAP\6`, registry.QUERY_VALUE)
	if err != nil {
		return "", false
	}
	defer k.Close()
	p, typ, err := k.GetStringValue("Path")
	if err != nil {
		return "", false
	}
	if typ == registry.EXPAND_SZ {
		if x, err := registry.ExpandString(p); err == nil {
			p = x
		}
	}
	if !filepath.IsAbs(p) {
		if sys, err := windows.GetSystemDirectory(); err == nil {
			p = filepath.Join(sys, p)
		}
	}
	_, err = os.Stat(p)
	return p, err == nil
}

// Install extrae el MSI incluido y lo instala. Este MSI pide reiniciar siempre
// (3010), aunque no sea necesario, así que ese código se trata como correcto.
func Install(hwnd uintptr, logDir string, logf func(string, ...any)) error {
	dir, err := os.MkdirTemp("", "educarex-wifi-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "EAP-GTC-x64.msi")
	if err := os.WriteFile(path, assets.MSI, 0o600); err != nil {
		return err
	}
	// Se bloquea la escritura mientras dura la instalación y se comprueba la
	// huella con el fichero ya bloqueado: nadie puede cambiarlo entre medias.
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil,
		windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return err
	}
	if hex.EncodeToString(sum.Sum(nil)) != assets.MSISHA256 {
		return errors.New("el instalador del plugin está dañado")
	}

	code, err := elevate.Run(hwnd, "msiexec.exe",
		fmt.Sprintf(`/i "%s" /quiet /norestart /L*v "%s"`, path, filepath.Join(logDir, "msi.log")))
	if err != nil {
		return err
	}
	logf("msiexec: código %d", code)
	switch code {
	case 0, 1641, 3010:
	case 1602:
		return elevate.ErrCancelled
	case 1618:
		return ErrBusy
	default:
		return fmt.Errorf("msiexec terminó con el código %d", code)
	}
	if _, ok := Installed(); !ok {
		return errors.New("el plugin no aparece registrado tras instalarlo")
	}
	return nil
}
