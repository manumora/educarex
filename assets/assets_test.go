package assets

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"io"
	"strings"
	"testing"
)

func TestMSIHash(t *testing.T) {
	s := sha256.Sum256(MSI)
	if got := hex.EncodeToString(s[:]); got != MSISHA256 {
		t.Fatalf("huella del MSI = %s", got)
	}
}

func TestProfileXML(t *testing.T) {
	d := xml.NewDecoder(strings.NewReader(ProfileXML))
	for {
		if _, err := d.Token(); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"<name>educarex</name>", "<hex>" + hex.EncodeToString([]byte("educarex")) + "</hex>",
		"<authentication>WPA2</authentication>", "<Type>6</Type>", "<connectionMode>auto</connectionMode>"} {
		if !strings.Contains(ProfileXML, s) {
			t.Errorf("falta %s", s)
		}
	}
}
