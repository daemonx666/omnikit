package wifitools

import (
	"encoding/hex"
	"encoding/xml"
	"io"
	"strings"
	"unicode/utf8"
)

// Windows parsers (WLAN profile XML and `netsh wlan show profile` output), kept free of build tags so they are tested everywhere.

// winProfile is what we read from a WLANProfile XML document.
type winProfile struct {
	ProfileName string
	SSID        string
	Security    string // friendly authentication name, "" if unknown
	HasKey      bool   // a sharedKey element is present
	Protected   bool   // key material is encrypted (the caller was not allowed to read it in clear)
	KeyMaterial string // plain text when !Protected
}

type wlanProfileXML struct {
	Name       string `xml:"name"`
	SSIDConfig struct {
		SSID struct {
			Hex  string `xml:"hex"`
			Name string `xml:"name"`
		} `xml:"SSID"`
	} `xml:"SSIDConfig"`
	MSM struct {
		Security struct {
			AuthEncryption struct {
				Authentication string `xml:"authentication"`
				Encryption     string `xml:"encryption"`
			} `xml:"authEncryption"`
			SharedKey *struct {
				KeyType     string `xml:"keyType"`
				Protected   string `xml:"protected"`
				KeyMaterial string `xml:"keyMaterial"`
			} `xml:"sharedKey"`
		} `xml:"security"`
	} `xml:"MSM"`
}

// parseProfileXML parses a WLANProfile document (UTF-16 decoded by the caller).
func parseProfileXML(doc string) (*winProfile, error) {
	// The document may declare encoding="UTF-16"; we already hold a Go string.
	doc = strings.TrimPrefix(doc, "\ufeff")
	var x wlanProfileXML
	d := xml.NewDecoder(strings.NewReader(doc))
	d.CharsetReader = func(_ string, in io.Reader) (io.Reader, error) { return in, nil }
	if err := d.Decode(&x); err != nil {
		return nil, err
	}
	p := &winProfile{ProfileName: strings.TrimSpace(x.Name)}
	p.SSID = strings.TrimSpace(x.SSIDConfig.SSID.Name)
	if p.SSID == "" && x.SSIDConfig.SSID.Hex != "" {
		if b, err := hex.DecodeString(strings.TrimSpace(x.SSIDConfig.SSID.Hex)); err == nil && utf8.Valid(b) {
			p.SSID = string(b)
		}
	}
	if p.SSID == "" {
		p.SSID = p.ProfileName
	}
	sec := x.MSM.Security
	p.Security = friendlySecurity(sec.AuthEncryption.Authentication, sec.AuthEncryption.Encryption)
	if k := sec.SharedKey; k != nil {
		p.HasKey = true
		p.Protected = strings.EqualFold(strings.TrimSpace(k.Protected), "true")
		if !p.Protected {
			p.KeyMaterial = k.KeyMaterial
		}
	}
	return p, nil
}

func friendlySecurity(auth, enc string) string {
	switch strings.ToLower(strings.TrimSpace(auth)) {
	case "open":
		if strings.EqualFold(strings.TrimSpace(enc), "wep") {
			return "WEP"
		}
		return "Open"
	case "shared":
		return "WEP"
	case "wpapsk":
		return "WPA-Personal"
	case "wpa2psk":
		return "WPA2-Personal"
	case "wpa3sae", "wpa3":
		return "WPA3-Personal"
	case "wpa":
		return "WPA-Enterprise"
	case "wpa2":
		return "WPA2-Enterprise"
	case "wpa3ent", "wpa3ent192":
		return "WPA3-Enterprise"
	case "owe":
		return "OWE"
	}
	return strings.TrimSpace(auth)
}

// netshKeyLabels are the "Key Content" labels of localized netsh output we know. Matching is exact
// on the label; if none matches, parseNetshKey falls back to position.
var netshKeyLabels = []string{
	"key content", "关键内容", "金鑰內容", "schlüsselinhalt", "contenu de la clé",
	"contenido de la clave", "contenuto chiave", "conteúdo da chave", "содержимое ключа",
	"キー コンテンツ", "키 콘텐츠", "sleutelinhoud",
}

type kv struct{ label, value string }

// splitKV splits "    Key Content            : secret" at the first ASCII or full-width colon.
func splitKV(line string) (kv, bool) {
	i := strings.IndexAny(line, ":")
	j := strings.Index(line, "：")
	sep := 1
	if j >= 0 && (i < 0 || j < i) {
		i, sep = j, len("：")
	}
	if i <= 0 {
		return kv{}, false
	}
	label := strings.TrimSpace(line[:i])
	if label == "" {
		return kv{}, false
	}
	// Only a single space after the colon is formatting; keep the rest verbatim apart from the line end.
	value := strings.TrimPrefix(line[i+sep:], " ")
	return kv{label, strings.TrimRight(value, "\r")}, true
}

// parseNetshKey extracts the Wi-Fi password from `netsh wlan show profile name=<x> key=clear`.
//
// The output is localized, so we (1) look for a known "Key Content" label and, failing that,
// (2) find the third section (title line followed by a line of dashes: Profile information,
// Connectivity settings, Security settings, Cost settings) and take its last "label : value"
// line, which is Key Content whenever the profile has a key. Limits: the caller must only use
// this for profiles that have a key (an open network's last line is "Security key : Absent");
// the section order is assumed stable across Windows 10/11; non-ASCII passwords may be
// garbled when the console code page is not UTF-8.
func parseNetshKey(out string) (string, bool) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	for _, l := range lines {
		if p, ok := splitKV(l); ok {
			lab := strings.ToLower(p.label)
			for _, k := range netshKeyLabels {
				if lab == k {
					return p.value, p.value != ""
				}
			}
		}
	}
	section := -1
	var last *kv
	for i, l := range lines {
		if i+1 < len(lines) && isDashLine(lines[i+1]) && strings.TrimSpace(l) != "" && !isDashLine(l) {
			section++
			continue
		}
		if section == 2 {
			if p, ok := splitKV(l); ok {
				q := p
				last = &q
			}
		}
		if section > 2 {
			break
		}
	}
	if last != nil && last.value != "" {
		return last.value, true
	}
	return "", false
}

func isDashLine(s string) bool {
	s = strings.TrimSpace(s)
	return len(s) >= 3 && strings.Trim(s, "-") == ""
}
