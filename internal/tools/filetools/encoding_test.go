package filetools

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding"
	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/encoding/japanese"
	"golang.org/x/text/encoding/korean"
	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/traditionalchinese"
	"golang.org/x/text/encoding/unicode"
)

func enc(t *testing.T, e encoding.Encoding, s string) []byte {
	t.Helper()
	b, err := e.NewEncoder().Bytes([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestDetectEncoding(t *testing.T) {
	zh := "这是一个测试文件，包含简体中文。我们需要确认编码检测是否正确，数据没有丢失。\n"
	tw := "這是一個測試檔案，包含繁體中文。我們需要確認編碼檢測是否正確，資料沒有遺失。\n"
	ja := "これはテスト用のファイルです。日本語のひらがなとカタカナを含んでいます。\n"
	ko := "이것은 테스트 파일입니다. 한국어 문장이 들어 있습니다.\n"
	cases := []struct {
		name string
		data []byte
		want string
	}{
		{"ascii", []byte("hello world\n"), encASCII},
		{"empty", nil, encASCII},
		{"utf8", []byte(zh), encUTF8},
		{"utf8 emoji", []byte("ok 😀 好\n"), encUTF8},
		{"utf8 bom", append([]byte{0xEF, 0xBB, 0xBF}, zh...), encUTF8BOM},
		{"utf16le bom", enc(t, unicode.UTF16(unicode.LittleEndian, unicode.ExpectBOM), zh), encUTF16LE},
		{"utf16be bom", enc(t, unicode.UTF16(unicode.BigEndian, unicode.ExpectBOM), zh), encUTF16BE},
		{"utf16le no bom", enc(t, unicode.UTF16(unicode.LittleEndian, unicode.IgnoreBOM), "plain ascii text in utf16\n"), encUTF16LE},
		{"gbk", enc(t, simplifiedchinese.GBK, zh), encGB18030},
		{"gb18030", enc(t, simplifiedchinese.GB18030, zh), encGB18030},
		{"big5", enc(t, traditionalchinese.Big5, tw), encBig5},
		{"shift_jis", enc(t, japanese.ShiftJIS, ja), encSJIS},
		{"euc-kr", enc(t, korean.EUCKR, ko), encEUCKR},
		{"win1252", enc(t, charmap.Windows1252, "Café résumé naïve façade — “quoted”\n"), encWin1252},
	}
	for _, c := range cases {
		if got := detectEncoding(c.data, false); got != c.want {
			t.Errorf("%s: got %s want %s", c.name, got, c.want)
		}
	}
	// A truncated sample cutting a multi-byte character is still UTF-8.
	cut := []byte(zh)[:len(zh)-2]
	if detectEncoding(cut, true) != encUTF8 {
		t.Error("truncated utf-8 sample")
	}
	if detectEncoding(cut, false) == encUTF8 {
		t.Error("broken utf-8 file must not be called utf-8")
	}
}

func convert(t *testing.T, in []byte, from, to, eol string) ([]byte, error) {
	t.Helper()
	var out bytes.Buffer
	err := convertText(context.Background(), bytes.NewReader(in), &out, from, to, eol)
	return out.Bytes(), err
}

func TestConvertText(t *testing.T) {
	zh := "中文内容 line1\r\nline2\rline3\nend"
	gbk := enc(t, simplifiedchinese.GBK, zh)
	out, err := convert(t, gbk, encGB18030, encUTF8, "keep")
	if err != nil || string(out) != zh {
		t.Fatalf("gbk→utf8: %q %v", out, err)
	}
	out, _ = convert(t, []byte(zh), encUTF8, encUTF8BOM, "keep")
	if !bytes.HasPrefix(out, bomUTF8) || string(out[3:]) != zh {
		t.Error("utf8 bom")
	}
	back, _ := convert(t, out, encUTF8BOM, encUTF8, "keep")
	if string(back) != zh {
		t.Error("bom not stripped on decode")
	}
	out, _ = convert(t, []byte(zh), encUTF8, encUTF8, "lf")
	if string(out) != "中文内容 line1\nline2\nline3\nend" {
		t.Errorf("lf: %q", out)
	}
	out, _ = convert(t, []byte(zh), encUTF8, encUTF8, "crlf")
	if string(out) != "中文内容 line1\r\nline2\r\nline3\r\nend" {
		t.Errorf("crlf: %q", out)
	}
	// \r at the end of a chunk boundary: large input with CRLF everywhere.
	big := strings.Repeat("abc\r\n", 100000)
	out, _ = convert(t, []byte(big), encUTF8, encUTF8, "lf")
	if string(out) != strings.Repeat("abc\n", 100000) {
		t.Error("crlf across buffer boundaries")
	}
	out, _ = convert(t, []byte("a\n"), encUTF8, encUTF16LE, "keep")
	if !bytes.Equal(out, []byte{0xFF, 0xFE, 'a', 0, '\n', 0}) {
		t.Errorf("utf16le: % x", out)
	}
	// Round trip through every target.
	for _, to := range []string{encGB18030, encGBK, encBig5, encSJIS, encUTF16LE} {
		src := "漢字 test"
		if to == encSJIS || to == encBig5 {
			src = "漢字 test"
		}
		b, err := convert(t, []byte(src), encUTF8, to, "keep")
		if err != nil {
			t.Errorf("%s: %v", to, err)
			continue
		}
		from := to
		if to == encGBK {
			from = encGB18030
		}
		r, err := convert(t, b, from, encUTF8, "keep")
		if err != nil || string(r) != src {
			t.Errorf("%s round trip: %q %v", to, r, err)
		}
	}
	// Unrepresentable characters and invalid input are errors, not silent loss.
	if _, err := convert(t, []byte("emoji 😀"), encUTF8, encGBK, "keep"); err == nil {
		t.Error("emoji → GBK should fail")
	}
	if _, err := convert(t, []byte{0x81, 0x20, 0x41}, encBig5, encUTF8, "keep"); err == nil {
		t.Error("invalid big5 should fail")
	}
	if _, err := convert(t, nil, "klingon", encUTF8, "keep"); err == nil {
		t.Error("unknown encoding")
	}
}

func TestEncodingTool(t *testing.T) {
	dir := t.TempDir()
	zh := "测试内容\r\n第二行\r\n"
	src := filepath.Join(dir, "a.txt")
	os.WriteFile(src, enc(t, simplifiedchinese.GBK, zh), 0o644)

	res, err := runTool(t, encodingTool(), `{"from":"auto","to":"utf-8","eol":"lf"}`, src)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(res.Outputs[0]) != "a-utf8.txt" || read(t, res.Outputs[0]) != "测试内容\n第二行\n" {
		t.Fatalf("out %v %q", res.Outputs, read(t, res.Outputs[0]))
	}
	if res.Note != "gb18030 → utf-8" {
		t.Errorf("note %q", res.Note)
	}
	if read(t, src) == "" || !bytes.Equal([]byte(read(t, src)), enc(t, simplifiedchinese.GBK, zh)) {
		t.Error("original modified without Replace")
	}

	// Replace in place keeps one file and the mode.
	os.Chmod(src, 0o600)
	res, err = runTool(t, encodingTool(), `{"to":"utf-8","replace":true}`, src)
	if err != nil {
		t.Fatal(err)
	}
	if res.Outputs[0] != src || read(t, src) != zh {
		t.Fatalf("replace: %q", read(t, src))
	}
	if fi, _ := os.Stat(src); fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", fi.Mode())
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 2 { // a.txt + a-utf8.txt
		t.Errorf("leftover temp files: %v", ents)
	}
	// Failed conversion with Replace leaves the original alone.
	em := filepath.Join(dir, "e.txt")
	os.WriteFile(em, []byte("emoji 😀"), 0o644)
	if _, err := runTool(t, encodingTool(), `{"to":"gbk","replace":true}`, em); err == nil {
		t.Error("expected failure")
	}
	if read(t, em) != "emoji 😀" {
		t.Error("original damaged")
	}
	if _, err := runTool(t, encodingTool(), `{"to":"nope"}`, em); err == nil {
		t.Error("bad target")
	}

	s := New(Deps{})
	infos := s.DetectEncodings([]string{src, filepath.Join(dir, "missing")})
	if infos[0].Encoding != encUTF8 || infos[1].Error == "" {
		t.Errorf("DetectEncodings %+v", infos)
	}
}
