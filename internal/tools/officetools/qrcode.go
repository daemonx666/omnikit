package officetools

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"unicode/utf8"

	"github.com/skip2/go-qrcode"
)

// QRPNG returns only the rendered PNG. No history is kept for QR payloads.
func (s *Service) QRPNG(text string, size int, recovery string) (string, error) {
	levels := map[string]qrcode.RecoveryLevel{"L": qrcode.Low, "M": qrcode.Medium, "Q": qrcode.High, "H": qrcode.Highest}
	level, ok := levels[recovery]
	if !ok || (size != 256 && size != 512 && size != 1024) || len(text) == 0 || len(text) > 2953 || !utf8.ValidString(text) {
		return "", errors.New("qr_input")
	}
	png, err := qrcode.Encode(text, level, size)
	if err != nil {
		return "", errors.New("qr_capacity")
	}
	return base64.StdEncoding.EncodeToString(png), nil
}

// QRText decodes untrusted images locally. Bound dimensions before allocating the raster.
func (s *Service) QRText(encoded string) (string, error) {
	const maxBytes = 8 << 20
	if len(encoded) > base64.StdEncoding.EncodedLen(maxBytes) {
		return "", errors.New("qr_size")
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) > maxBytes {
		return "", errors.New("qr_input")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || (format != "jpeg" && format != "png") {
		return "", errors.New("qr_format")
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 8192 || cfg.Height > 8192 || cfg.Width*cfg.Height > 12000000 {
		return "", errors.New("qr_size")
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", errors.New("qr_format")
	}
	text, ok := decodeQR(img)
	if !ok || !utf8.ValidString(text) {
		return "", errors.New("qr_not_found")
	}
	return text, nil
}
