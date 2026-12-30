// Package assets contiene los ficheros incluidos dentro del ejecutable.
package assets

import _ "embed"

// MSISHA256 es la huella del instalador de Aruba que se probó y se incluye.
const MSISHA256 = "57447144d527cf9876b9734abdbd29be6b152c450e3c4456605216f91b461eb5"

//go:embed EAP-GTC-x64.msi
var MSI []byte

//go:embed educarex.xml
var ProfileXML string
