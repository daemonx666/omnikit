package officetools

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestLocalQRCodes(t *testing.T) {
	s := new(Service)
	for _, level := range []string{"L", "M", "Q", "H"} {
		const input = "OmniKit 工作台\nhttps://example.org/a?a=1&b=2"
		data, err := s.QRPNG(input, 512, level)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := s.QRText(data); err != nil || got != input {
			t.Fatalf("%s round trip = %q, %v", level, got, err)
		}
	}
	for _, bad := range []string{"", strings.Repeat("x", 3000), strings.Repeat("界", 600)} {
		if _, err := s.QRPNG(bad, 512, "H"); err == nil {
			t.Error("accepted invalid payload")
		}
	}
	if _, err := s.QRPNG("x", 65536, "H"); err == nil {
		t.Error("accepted invalid dimensions")
	}
	if _, err := s.QRPNG("x", 512, "unknown"); err == nil {
		t.Error("accepted invalid recovery level")
	}
	if _, err := s.QRText(base64.StdEncoding.EncodeToString([]byte("this is not an image"))); err == nil {
		t.Error("accepted invalid image")
	}
}
