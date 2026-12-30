// Package reason traduce los motivos de fallo de Windows a mensajes para el usuario.
package reason

// Rangos de L2_REASON_CODE (l2cmn.h de Windows).
const (
	acBase       = 0x20000
	msmBase      = 0x30000
	securityBase = 0x40000
	onexBase     = 0x50000
	group        = 0x10000
)

const (
	MsgCredentials = "La red ha rechazado la conexión. Revisa el usuario y la contraseña de Rayuela y vuelve a intentarlo."
	MsgRange       = "No se ha podido llegar a la red educarex. Acércate a un punto wifi del centro y vuelve a intentarlo."
	MsgSecurity    = "Windows no ha podido completar la conexión segura. Reinicia el equipo y vuelve a intentarlo."
	MsgTimeout     = "La conexión está tardando demasiado. Comprueba que estás en el centro, reinicia el equipo y vuelve a intentarlo."
)

// Explain devuelve el mensaje para un código de motivo. Cero significa que
// Windows no dio ninguno.
func Explain(code uint32) string {
	switch {
	case code >= onexBase && code < onexBase+group:
		return MsgCredentials
	case code >= securityBase && code < securityBase+group:
		return MsgSecurity
	case code >= acBase && code < msmBase+group:
		return MsgRange
	}
	return MsgTimeout
}
