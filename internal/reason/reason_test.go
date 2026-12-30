package reason

import "testing"

func TestExplain(t *testing.T) {
	for code, want := range map[uint32]string{
		0: MsgTimeout, 0x28002: MsgRange, 0x38002: MsgRange,
		0x48005: MsgSecurity, 0x50005: MsgCredentials, 0x80001: MsgTimeout,
	} {
		if got := Explain(code); got != want {
			t.Errorf("%#x: %s", code, got)
		}
	}
}

func TestWrap(t *testing.T) {
	if got := Wrap("uno dos tres añil", 8); got != "uno dos\r\ntres\r\nañil" {
		t.Errorf("%q", got)
	}
}
