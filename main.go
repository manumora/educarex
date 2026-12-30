//go:build windows

// educarex-wifi configura y conecta la red wifi educarex en Windows.
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"educarex/assets"
	"educarex/internal/elevate"
	"educarex/internal/plugin"
	"educarex/internal/reason"
	"educarex/internal/wlan"

	"golang.org/x/sys/windows"
)

const version = "0.1.0"

const (
	connectTimeout = 45 * time.Second
	promptTimeout  = 3 * time.Minute
)

// userError es un error con un mensaje apto para el usuario final.
type userError struct {
	msg string
	err error
}

func (e *userError) Error() string { return e.msg + ": " + fmt.Sprint(e.err) }
func (e *userError) Unwrap() error { return e.err }

func fail(err error, msg string) error { return &userError{msg, err} }

func openLog() (dir string) {
	base, err := os.UserCacheDir() // %LOCALAPPDATA%
	if err != nil {
		base = os.TempDir()
	}
	dir = filepath.Join(base, "educarex-wifi")
	_ = os.MkdirAll(dir, 0o700)
	f, err := os.OpenFile(filepath.Join(dir, "log.txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err == nil {
		log.SetOutput(f)
	}
	v := windows.RtlGetVersion()
	log.Printf("--- educarex-wifi %s, Windows %d.%d.%d", version, v.MajorVersion, v.MinorVersion, v.BuildNumber)
	return dir
}

// checkArch rechaza ARM64: el plugin es x64 y EAPHost no podría cargarlo.
func checkArch() error {
	var process, native uint16
	if err := windows.IsWow64Process2(windows.CurrentProcess(), &process, &native); err != nil {
		return nil // versiones antiguas de Windows, que no existen en ARM64
	}
	if native != 0x8664 {
		return fail(fmt.Errorf("arquitectura %#x", native),
			"Este equipo tiene un procesador ARM y no es compatible con la red educarex. Consulta con el administrador informático del centro.")
	}
	return nil
}

// connect hace todo el proceso. status informa del paso actual.
func connect(hwnd uintptr, logDir, user, pass string, status func(string)) error {
	if err := checkArch(); err != nil {
		return err
	}

	status("Comprobando la wifi del equipo...")
	c, err := wlan.Open()
	switch {
	case errors.Is(err, wlan.ErrNoAdapter), errors.Is(err, windows.ERROR_SERVICE_NOT_ACTIVE):
		return fail(err, "No se ha encontrado una tarjeta wifi en funcionamiento en este equipo.")
	case errors.Is(err, wlan.ErrRadioOff):
		return fail(err, "La wifi está apagada. Enciéndela, desactiva el modo avión y vuelve a intentarlo.")
	case err != nil:
		return fail(err, "Windows no permite usar la wifi en este momento. Reinicia el equipo y vuelve a intentarlo.")
	}
	defer c.Close()
	log.Printf("adaptador: %s", c.Desc)

	path, ok := plugin.Installed()
	if ok {
		log.Printf("plugin ya instalado: %s", path)
	} else {
		status("Instalando el componente necesario. Pulsa «Sí» cuando Windows pida permiso...")
		err := plugin.Install(hwnd, logDir, log.Printf)
		switch {
		case errors.Is(err, elevate.ErrCancelled):
			return fail(err, "Hace falta tu permiso para instalar el componente. Vuelve a intentarlo y pulsa «Sí».")
		case errors.Is(err, plugin.ErrBusy):
			return fail(err, "Windows está instalando otra cosa. Espera unos minutos y vuelve a intentarlo.")
		case err != nil:
			return fail(err, "No se ha podido instalar el componente necesario. Avisa al administrador informático del centro.")
		}
	}

	status("Configurando la red educarex...")
	err = c.SetProfile(assets.ProfileXML, func() error {
		code, err := elevate.Run(hwnd, "netsh.exe", "wlan delete profile name="+wlan.Profile)
		if err == nil && code != 0 {
			err = fmt.Errorf("netsh terminó con el código %d", code)
		}
		return err
	})
	if errors.Is(err, elevate.ErrCancelled) {
		return fail(err, "Hace falta tu permiso para sustituir la configuración anterior. Vuelve a intentarlo y pulsa «Sí».")
	} else if err != nil {
		return fail(err, "No se ha podido configurar la red educarex.")
	}

	filler := wlan.StartFiller(user, pass, log.Printf)
	defer filler.Stop()
	timeout := connectTimeout
	if err := c.StoreCredentials(hwnd, assets.ProfileXML, user, pass, log.Printf); err != nil {
		log.Printf("credenciales no guardadas de antemano: %v", err)
		timeout = promptTimeout
	} else {
		log.Print("credenciales guardadas en el perfil")
	}
	filler.Reset()

	if timeout == promptTimeout {
		status("Conectando... Si Windows muestra un aviso sobre educarex, púlsalo.")
	} else {
		status("Conectando...")
	}
	code, err := c.Connect(timeout, filler.Rejected, log.Printf)
	if err == nil {
		log.Print("conectado")
		return nil
	}
	select {
	case <-filler.Rejected:
		return fail(err, reason.MsgCredentials)
	default:
		return fail(fmt.Errorf("%w (motivo %#x)", err, code), reason.Explain(code))
	}
}

func main() {
	dir := openLog()
	if err := runUI(dir); err != nil {
		log.Printf("interfaz: %v", err)
		text, _ := windows.UTF16PtrFromString("No se ha podido abrir el programa.\n\n" + err.Error())
		title, _ := windows.UTF16PtrFromString("Wifi educarex")
		_, _ = windows.MessageBox(0, text, title, windows.MB_ICONERROR)
		os.Exit(1)
	}
}

// cleanUser quita los espacios que se cuelan al copiar y pegar.
func cleanUser(s string) string { return strings.TrimSpace(s) }
