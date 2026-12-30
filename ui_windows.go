package main

import (
	"errors"
	"log"
	"unicode/utf16"

	"educarex/internal/gtc"
	"educarex/internal/reason"

	"github.com/tailscale/walk"
	. "github.com/tailscale/walk/declarative"
	"github.com/tailscale/win"
)

// keys añade a la ventana principal el manejo de teclado de un diálogo: Tab
// cambia de campo e Intro pulsa el botón.
type keys struct {
	mw    *walk.MainWindow
	order []walk.Widget
	enter func()
}

func (k *keys) OnPreTranslate(msg *win.MSG) bool {
	if msg.Message != win.WM_KEYDOWN || !win.IsChild(k.mw.Handle(), msg.HWnd) {
		return false
	}
	switch msg.WParam {
	case win.VK_RETURN:
		k.enter()
		return true
	case win.VK_TAB:
		n, at := len(k.order), -1
		step := 1
		if win.GetKeyState(win.VK_SHIFT) < 0 {
			step, at = n-1, 0
		}
		for i, w := range k.order {
			if w.Handle() == win.GetFocus() {
				at = i
			}
		}
		for range n {
			at = (at + step) % n
			if k.order[at].Enabled() {
				k.order[at].SetFocus()
				break
			}
		}
		return true
	}
	return false
}

func runUI(logDir string) error {
	app, err := walk.InitApp()
	if err != nil {
		return err
	}
	var (
		mw         *walk.MainWindow
		user, pass *walk.LineEdit
		show       *walk.CheckBox
		button     *walk.PushButton
		state      *walk.TextLabel
		bar        *walk.ProgressBar
		busy, done bool
	)
	say := func(s string) { state.SetText(reason.Wrap(s, 52)) }
	setBusy := func(b bool) {
		busy = b
		user.SetEnabled(!b)
		pass.SetEnabled(!b)
		show.SetEnabled(!b)
		button.SetEnabled(!b)
		bar.SetVisible(b)
	}
	start := func() {
		if done {
			mw.Close()
			return
		}
		if busy {
			return
		}
		u, p := cleanUser(user.Text()), pass.Text()
		switch {
		case u == "" || p == "":
			say("Escribe tu usuario y tu contraseña de Rayuela.")
			return
		case len(utf16.Encode([]rune(u))) > gtc.MaxLen || len(utf16.Encode([]rune(p))) > gtc.MaxLen:
			say("El usuario o la contraseña son demasiado largos.")
			return
		}
		setBusy(true)
		hwnd := uintptr(mw.Handle())
		go func() {
			err := connect(hwnd, logDir, u, p, func(s string) {
				mw.Synchronize(func() { say(s) })
			})
			mw.Synchronize(func() {
				setBusy(false)
				if err == nil {
					done = true
					pass.SetText("")
					user.SetEnabled(false)
					pass.SetEnabled(false)
					show.SetEnabled(false)
					say("¡Conectado! A partir de ahora este equipo se conectará solo a educarex.")
					button.SetText("Cerrar")
					return
				}
				log.Printf("error: %v", err)
				msg := "Ha ocurrido un error inesperado. Reinicia el equipo y vuelve a intentarlo."
				var ue *userError
				if errors.As(err, &ue) {
					msg = ue.msg
				}
				say(msg)
				button.SetText("Reintentar")
			})
		}()
	}

	icon, _ := walk.NewIconFromResourceId(1)
	var iconProp Property
	if icon != nil {
		iconProp = icon
	}
	err = MainWindow{
		AssignTo: &mw,
		Title:    "Wifi educarex",
		Icon:     iconProp,
		Size:     Size{Width: 440, Height: 400},
		MinSize:  Size{Width: 440, Height: 400},
		Font:     Font{Family: "Segoe UI", PointSize: 10},
		Layout:   VBox{Margins: Margins{Left: 24, Top: 20, Right: 24, Bottom: 20}, Spacing: 8},
		Children: []Widget{
			Label{Text: "Conectar a la wifi educarex", Font: Font{Family: "Segoe UI", PointSize: 15, Bold: true}, MinSize: Size{Height: 34}},
			Label{Text: "Usuario de Rayuela:"},
			LineEdit{AssignTo: &user},
			Label{Text: "Contraseña de Rayuela:"},
			LineEdit{AssignTo: &pass, PasswordMode: true},
			CheckBox{AssignTo: &show, Text: "Mostrar contraseña", Alignment: AlignHNearVCenter, OnCheckedChanged: func() {
				pass.SetPasswordMode(!show.Checked())
			}},
			TextLabel{AssignTo: &state, Text: "Úsalo solo en tu equipo personal y estando en el centro.", MinSize: Size{Height: 72}},
			ProgressBar{AssignTo: &bar, MarqueeMode: true, Visible: false},
			VSpacer{},
			PushButton{AssignTo: &button, Text: "Conectar", MinSize: Size{Height: 36}, OnClicked: start},
		},
	}.Create()
	if err != nil {
		return err
	}
	app.AddGlobalPreTranslateHandler(&keys{mw, []walk.Widget{user, pass, show, button}, start})
	bar.SetVisible(false) // el estilo de barra continua la vuelve a mostrar al crearla
	// No se cierra a medias: dejaría una instalación sin terminar.
	mw.Closing().Attach(func(canceled *bool, _ walk.CloseReason) {
		if busy {
			*canceled = true
		}
	})
	mw.SetVisible(true)
	user.SetFocus()
	app.Run()
	return nil
}
