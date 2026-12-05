package wifitools

import (
	"context"
	"errors"
	"strings"
	"testing"
)

const hwPorts = `
Hardware Port: Ethernet Adapter (en3)
Device: en3
Ethernet Address: 4e:db:ad:30:8d:75

Hardware Port: Wi-Fi
Device: en0
Ethernet Address: aa:bb:cc:dd:ee:ff

Hardware Port: Thunderbolt Bridge
Device: bridge0
`

func TestParseWifiDevice(t *testing.T) {
	if got := parseWifiDevice(hwPorts); got != "en0" {
		t.Fatalf("got %q", got)
	}
	if got := parseWifiDevice("Hardware Port: Ethernet\nDevice: en1\n"); got != "" {
		t.Fatalf("got %q", got)
	}
	if got := parseWifiDevice("Hardware Port: AirPort\nDevice: en1\n"); got != "en1" {
		t.Fatalf("got %q", got)
	}
}

func TestParsePreferredNetworks(t *testing.T) {
	out := "Preferred networks on en0:\n\tHome WiFi\n\t中文 网络\n\tHome WiFi\n\t a b;c \n\n"
	got := parsePreferredNetworks(out)
	want := []string{"Home WiFi", "中文 网络", " a b;c "}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
	if got := parsePreferredNetworks("Preferred networks on en0:\n"); len(got) != 0 {
		t.Fatalf("got %q", got)
	}
}

func TestParseCurrentNetwork(t *testing.T) {
	cases := map[string]string{
		"Current Wi-Fi Network: Office\n":                   "Office",
		"Current Wi-Fi Network: <redacted>\n":               "",
		"You are not associated with an AirPort network.\n": "",
		"": "",
	}
	for in, want := range cases {
		if got := parseCurrentNetwork(in); got != want {
			t.Errorf("%q: got %q want %q", in, got, want)
		}
	}
}

func TestClassifySecurityError(t *testing.T) {
	code := func(err error) string {
		var we *WifiError
		if errors.As(err, &we) {
			return we.Code
		}
		return "other:" + err.Error()
	}
	cases := []struct {
		exit   int
		stderr string
		want   string
	}{
		{128, "security: SecKeychainItemCopyContent: User canceled the operation.\n", CodeCancelled},
		{44, "security: SecKeychainSearchCopyNext: The specified item could not be found in the keychain.\n", CodeNotFound},
		{51, "security: The user name or passphrase you entered is not correct.\n", CodeDenied},
		{1, "weird\n", "other:weird"},
	}
	for _, c := range cases {
		if got := code(classifySecurityError(c.exit, c.stderr)); got != c.want {
			t.Errorf("%q: got %s want %s", c.stderr, got, c.want)
		}
	}
}

type call struct {
	name string
	args []string
}

func fake(calls *[]call, resp func(name string, args []string) (string, string, int)) runner {
	return func(_ context.Context, name string, args ...string) ([]byte, []byte, int, error) {
		*calls = append(*calls, call{name, args})
		o, e, x := resp(name, args)
		return []byte(o), []byte(e), x, nil
	}
}

func TestMacList(t *testing.T) {
	var calls []call
	run := fake(&calls, func(name string, args []string) (string, string, int) {
		switch args[0] {
		case "-listallhardwareports":
			return hwPorts, "", 0
		case "-listpreferredwirelessnetworks":
			return "Preferred networks on en0:\n\tA\n\tB\n", "", 0
		case "-getairportnetwork":
			return "Current Wi-Fi Network: B\n", "", 0
		}
		t.Fatalf("unexpected %v", args)
		return "", "", 1
	})
	res, err := macList(context.Background(), run)
	if err != nil {
		t.Fatal(err)
	}
	if res.Interface != "en0" || len(res.Networks) != 2 || res.Networks[0].Current || !res.Networks[1].Current {
		t.Fatalf("%+v", res)
	}
	for _, c := range calls {
		if c.name == "security" {
			t.Fatal("listing must never call security")
		}
	}
}

func TestMacListNoWifi(t *testing.T) {
	var calls []call
	run := fake(&calls, func(string, []string) (string, string, int) { return "Hardware Port: Ethernet\nDevice: en1\n", "", 0 })
	_, err := macList(context.Background(), run)
	var we *WifiError
	if !errors.As(err, &we) || we.Code != CodeNoWifi {
		t.Fatalf("got %v", err)
	}
}

func TestMacRevealArgvAndOutput(t *testing.T) {
	ssid := `evil"; rm -rf ~ #$(x) 'q'`
	var calls []call
	run := fake(&calls, func(string, []string) (string, string, int) { return "p@ss word \n\n", "", 0 })
	pw, err := macReveal(context.Background(), run, ssid)
	if err != nil {
		t.Fatal(err)
	}
	if pw != "p@ss word \n" { // only one line ending is removed
		t.Fatalf("got %q", pw)
	}
	c := calls[0]
	want := []string{"find-generic-password", "-D", "AirPort network password", "-a", ssid, "-w"}
	if c.name != "security" || strings.Join(c.args, "\x00") != strings.Join(want, "\x00") {
		t.Fatalf("%v", c)
	}
}

func TestMacRevealErrors(t *testing.T) {
	var calls []call
	run := fake(&calls, func(string, []string) (string, string, int) { return "", "User canceled the operation.", 128 })
	_, err := macReveal(context.Background(), run, "x")
	var we *WifiError
	if !errors.As(err, &we) || we.Code != CodeCancelled {
		t.Fatalf("got %v", err)
	}
}

const profileXML = `<?xml version="1.0"?>
<WLANProfile xmlns="http://www.microsoft.com/networking/WLAN/profile/v1">
	<name>Home-profile</name>
	<SSIDConfig><SSID><hex>486F6D65</hex><name>Home</name></SSID></SSIDConfig>
	<MSM><security>
		<authEncryption><authentication>WPA2PSK</authentication><encryption>AES</encryption><useOneX>false</useOneX></authEncryption>
		<sharedKey><keyType>passPhrase</keyType><protected>false</protected><keyMaterial>secret &amp; 密码</keyMaterial></sharedKey>
	</security></MSM>
</WLANProfile>`

func TestParseProfileXML(t *testing.T) {
	p, err := parseProfileXML("\ufeff" + profileXML)
	if err != nil {
		t.Fatal(err)
	}
	if p.ProfileName != "Home-profile" || p.SSID != "Home" || p.Security != "WPA2-Personal" || !p.HasKey || p.Protected || p.KeyMaterial != "secret & 密码" {
		t.Fatalf("%+v", p)
	}
}

func TestParseProfileXMLProtectedAndOpen(t *testing.T) {
	prot := strings.Replace(profileXML, "<protected>false</protected>", "<protected>true</protected>", 1)
	p, err := parseProfileXML(prot)
	if err != nil || !p.Protected || p.KeyMaterial != "" {
		t.Fatalf("%+v %v", p, err)
	}
	open := `<WLANProfile><name>Cafe</name><SSIDConfig><SSID><hex>43616665</hex></SSID></SSIDConfig><MSM><security><authEncryption><authentication>open</authentication><encryption>none</encryption></authEncryption></security></MSM></WLANProfile>`
	p, err = parseProfileXML(open)
	if err != nil || p.HasKey || p.SSID != "Cafe" || p.Security != "Open" {
		t.Fatalf("%+v %v", p, err)
	}
	if _, err := parseProfileXML("not xml"); err == nil {
		t.Fatal("want error")
	}
}

const netshEN = `
Profile Home on interface Wi-Fi:
=======================================================================

Applied: All User Profile

Profile information
-------------------
    Version                : 1
    Type                   : Wireless LAN
    Name                   : Home

Connectivity settings
---------------------
    Number of SSIDs        : 1
    SSID name              : "Home"

Security settings
-----------------
    Authentication         : WPA2-Personal
    Cipher                 : CCMP
    Authentication         : WPA2-Personal
    Cipher                 : GCMP
    Security key           : Present
    Key Content            : my pass: word

Cost settings
-------------
    Cost                   : Unrestricted
`

// Same structure with an unknown language.
const netshXX = `
Profil Heim auf Schnittstelle:
====
Angewendet: Alle

Profilinformationen
-------------------
    Version                : 1

Verbindungseinstellungen
---------------------
    SSID-Name              : "Heim"

Sicherheitseinstellungen
-----------------
    Authentifizierung      : WPA2-Personal
    Verschluesselung       : CCMP
    Sicherheitsschluessel  : Vorhanden
    Zzz Zzz                : geheim123

Kosteneinstellungen
-------------
    Kosten                 : Unbeschraenkt
`

const netshZH = "\r\n配置文件 家 接口 WLAN:\r\n====\r\n\r\n配置文件信息\r\n---------\r\n    版本 : 1\r\n\r\n连接设置\r\n---------\r\n    SSID 名称 : \"家\"\r\n\r\n安全设置\r\n---------\r\n    身份验证 : WPA2 - 个人\r\n    密码 : CCMP\r\n    安全密钥 : 存在\r\n    关键内容 : abc12345\r\n\r\n费用设置\r\n---------\r\n    费用 : 无限制\r\n"

func TestParseNetshKey(t *testing.T) {
	cases := []struct{ name, in, want string }{
		{"english", netshEN, "my pass: word"},
		{"unknown language (structural)", netshXX, "geheim123"},
		{"chinese CRLF", netshZH, "abc12345"},
	}
	for _, c := range cases {
		got, ok := parseNetshKey(c.in)
		if !ok || got != c.want {
			t.Errorf("%s: got %q ok=%v", c.name, got, ok)
		}
	}
	if _, ok := parseNetshKey("The profile is not found."); ok {
		t.Error("garbage must not yield a key")
	}
}

func TestFriendlySecurity(t *testing.T) {
	for in, want := range map[string]string{"WPA3SAE": "WPA3-Personal", "open": "Open", "WPA2": "WPA2-Enterprise", "weird": "weird"} {
		if got := friendlySecurity(in, "AES"); got != want {
			t.Errorf("%s: %s", in, got)
		}
	}
	if friendlySecurity("open", "WEP") != "WEP" {
		t.Error("open+WEP")
	}
}

func TestWifiQR(t *testing.T) {
	s := &Service{}
	u, err := s.WifiQR("WIFI:T:WPA;S:a;P:b;;")
	if err != nil || !strings.HasPrefix(u, "data:image/png;base64,") {
		t.Fatalf("%v %q", err, u)
	}
	if _, err := s.WifiQR(""); err == nil {
		t.Fatal("empty must fail")
	}
}

func TestWifiRevealEmptySSID(t *testing.T) {
	_, err := (&Service{}).WifiReveal("")
	var we *WifiError
	if !errors.As(err, &we) || we.Code != CodeNotFound {
		t.Fatalf("%v", err)
	}
}
