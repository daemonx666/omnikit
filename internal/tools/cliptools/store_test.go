package cliptools

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var testKey = bytes.Repeat([]byte{7}, 32)

func newTestStore(t *testing.T, encrypt bool) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "clipboard", "history.db")
	s, err := OpenStore(path, func() ([]byte, error) { return testKey, nil })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	if err := s.SetEncrypt(encrypt); err != nil {
		t.Fatal(err)
	}
	return s, path
}

func testPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.NRGBA{uint8(x), uint8(y), 99, 255})
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func text(s string) *Content { return &Content{Kind: KindText, Text: s, Source: "TestApp"} }

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func TestInsertDedupeAndOrder(t *testing.T) {
	for _, enc := range []bool{false, true} {
		t.Run(fmt.Sprint("encrypt=", enc), func(t *testing.T) {
			s, _ := newTestStore(t, enc)
			a, created, err := s.Add(text("alpha"), t0)
			if err != nil || !created {
				t.Fatal(err, created)
			}
			b, _, _ := s.Add(text("beta"), t0.Add(time.Second))
			a2, created, err := s.Add(text("alpha"), t0.Add(2*time.Second))
			if err != nil || created || a2 != a {
				t.Fatalf("dedupe: id %d vs %d created=%v err=%v", a2, a, created, err)
			}
			items, more, err := s.List(Query{})
			if err != nil || more || len(items) != 2 || items[0].ID != a || items[1].ID != b {
				t.Fatalf("order: %+v %v", items, err)
			}
			if items[0].Preview != "alpha" || items[0].Source != "TestApp" {
				t.Fatalf("fields: %+v", items[0])
			}
			if n, _ := s.Count(); n != 2 {
				t.Fatal(n)
			}
		})
	}
}

func TestKindsRoundTrip(t *testing.T) {
	for _, enc := range []bool{false, true} {
		s, _ := newTestStore(t, enc)
		img := testPNG(t, 400, 300)
		iid, _, err := s.Add(&Content{Kind: KindImage, Image: img}, t0)
		if err != nil {
			t.Fatal(err)
		}
		fid, _, err := s.Add(&Content{Kind: KindFiles, Files: []string{"/tmp/a.txt", "/tmp/dir/b.png"}}, t0.Add(time.Second))
		if err != nil {
			t.Fatal(err)
		}
		f, err := s.Get(iid)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeDataURL(f.Image)
		if err != nil || !bytes.Equal(got, img) || f.Preview != "400×300" || !strings.HasPrefix(f.Thumb, "data:image/png") {
			t.Fatalf("image: %v %q", err, f.Preview)
		}
		th, _ := decodeDataURL(f.Thumb)
		cfg, _ := png.DecodeConfig(bytes.NewReader(th))
		if cfg.Width > 160 || cfg.Height > 120 {
			t.Fatalf("thumb %dx%d", cfg.Width, cfg.Height)
		}
		ff, _ := s.Get(fid)
		if len(ff.Files) != 2 || ff.Files[1] != "/tmp/dir/b.png" || ff.Preview != "a.txt, b.png" || ff.Count != 2 {
			t.Fatalf("files: %+v", ff)
		}
		// Same image again dedupes.
		if _, created, _ := s.Add(&Content{Kind: KindImage, Image: img}, t0); created {
			t.Fatal("image duplicate created")
		}
		// Kind filter.
		items, _, _ := s.List(Query{Kind: KindFiles})
		if len(items) != 1 || items[0].ID != fid {
			t.Fatalf("filter: %+v", items)
		}
	}
}

func TestValidation(t *testing.T) {
	s, _ := newTestStore(t, false)
	bad := []*Content{
		{Kind: KindText, Text: "  \n"},
		{Kind: KindText, Text: strings.Repeat("x", MaxTextBytes+1)},
		{Kind: KindText, Text: "bad\xff"},
		{Kind: KindImage},
		{Kind: KindFiles},
		{Kind: "video"},
	}
	for i, c := range bad {
		if _, _, err := s.Add(c, t0); err == nil {
			t.Errorf("case %d accepted", i)
		}
	}
	if _, _, err := s.Add(&Content{Kind: KindImage, Image: []byte("not a png")}, t0); err == nil {
		t.Error("garbage image accepted")
	}
	if _, _, err := s.List(Query{Kind: "bogus"}); err == nil {
		t.Error("bogus kind accepted")
	}
}

func TestPinDeleteClear(t *testing.T) {
	s, _ := newTestStore(t, false)
	a, _, _ := s.Add(text("a"), t0)
	b, _, _ := s.Add(text("b"), t0.Add(time.Second))
	c, _, _ := s.Add(text("c"), t0.Add(2*time.Second))
	if err := s.Pin(a, true); err != nil {
		t.Fatal(err)
	}
	items, _, _ := s.List(Query{})
	if items[0].ID != a || !items[0].Pinned {
		t.Fatalf("pinned first: %+v", items)
	}
	if err := s.Delete(b); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(b); err == nil {
		t.Fatal("deleting twice succeeded")
	}
	if n, err := s.Clear(true); err != nil || n != 1 { // only c
		t.Fatal(n, err)
	}
	items, _, _ = s.List(Query{})
	if len(items) != 1 || items[0].ID != a {
		t.Fatalf("after clear keep pinned: %+v (c=%d)", items, c)
	}
	if n, _ := s.Clear(false); n != 1 {
		t.Fatal(n)
	}
	if n, _ := s.Count(); n != 0 {
		t.Fatal(n)
	}
}

func TestPrune(t *testing.T) {
	s, _ := newTestStore(t, false)
	pinned, _, _ := s.Add(text("old pinned"), t0.Add(-100*24*time.Hour))
	s.Pin(pinned, true)
	s.Add(text("very old"), t0.Add(-40*24*time.Hour))
	for i := 0; i < 5; i++ {
		s.Add(text(fmt.Sprint("recent ", i)), t0.Add(time.Duration(i)*time.Minute))
	}
	// Age: 30 days, no count limit.
	if n, err := s.Prune(0, 30, t0.Add(time.Hour)); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	// Count: keep 3 unpinned; the pinned one does not count and survives.
	if n, err := s.Prune(3, 0, t0.Add(time.Hour)); err != nil || n != 2 {
		t.Fatal(n, err)
	}
	items, _, _ := s.List(Query{})
	if len(items) != 4 || items[0].ID != pinned {
		t.Fatalf("%+v", items)
	}
	if items[1].Preview != "recent 4" || items[3].Preview != "recent 2" {
		t.Fatalf("kept the wrong ones: %+v", items)
	}
	// Re-copying an old entry refreshes it, so it is not pruned by age.
	s.Add(text("recent 2"), t0.Add(48*time.Hour))
	if n, _ := s.Prune(0, 1, t0.Add(48*time.Hour+time.Hour)); n != 2 {
		t.Fatalf("age prune after refresh removed %d", n)
	}
}

func TestSearchAndPaging(t *testing.T) {
	for _, enc := range []bool{false, true} {
		s, _ := newTestStore(t, enc)
		long := strings.Repeat("filler ", 100) + "NEEDLE at the end"
		s.Add(text(long), t0)
		s.Add(text("你好，世界"), t0.Add(time.Second))
		s.Add(&Content{Kind: KindImage, Image: testPNG(t, 8, 8)}, t0.Add(2*time.Second))
		for i := 0; i < 5; i++ {
			s.Add(text(fmt.Sprint("item number ", i)), t0.Add(time.Duration(10+i)*time.Second))
		}
		got, _, err := s.List(Query{Text: "needle"})
		if err != nil || len(got) != 1 {
			t.Fatalf("enc=%v full-text search: %v %v", enc, got, err)
		}
		if got, _, _ := s.List(Query{Text: "世界"}); len(got) != 1 {
			t.Fatal("cjk search")
		}
		if got, _, _ := s.List(Query{Text: "testapp"}); len(got) != 7 {
			t.Fatalf("source search: %d", len(got))
		}
		if got, _, _ := s.List(Query{Text: "8×8"}); len(got) != 1 || got[0].Kind != KindImage {
			t.Fatalf("image preview search: %+v", got)
		}
		page1, more, _ := s.List(Query{Text: "item number", Limit: 2})
		page3, more3, _ := s.List(Query{Text: "item number", Limit: 2, Offset: 4})
		if len(page1) != 2 || !more || len(page3) != 1 || more3 {
			t.Fatalf("paging: %d %v / %d %v", len(page1), more, len(page3), more3)
		}
		pg, more, _ := s.List(Query{Limit: 3, Offset: 3})
		if len(pg) != 3 || !more {
			t.Fatalf("plain paging: %d %v", len(pg), more)
		}
	}
}

func rawFiles(t *testing.T, path string) []byte {
	t.Helper()
	var all []byte
	for _, p := range []string{path, path + "-wal", path + "-journal"} {
		if b, err := os.ReadFile(p); err == nil {
			all = append(all, b...)
		}
	}
	return all
}

func TestEncryptionAtRestAndToggle(t *testing.T) {
	s, path := newTestStore(t, true)
	secret := "correct horse battery staple 密码"
	src := "SecretSourceApp"
	img := testPNG(t, 64, 64)
	s.Add(&Content{Kind: KindText, Text: secret, Source: src}, t0)
	s.Add(&Content{Kind: KindImage, Image: img}, t0)
	s.Add(&Content{Kind: KindFiles, Files: []string{"/Users/someone/private-plans.pdf"}}, t0)
	check := func(label string, wantPlain bool) {
		t.Helper()
		raw := rawFiles(t, path)
		for _, needle := range []string{secret, src, "private-plans", "64×64"} {
			if got := bytes.Contains(raw, []byte(needle)); got != wantPlain {
				t.Fatalf("%s: %q in db file = %v, want %v", label, needle, got, wantPlain)
			}
		}
		if got := bytes.Contains(raw, img[:64]); got != wantPlain {
			t.Fatalf("%s: image bytes in db file = %v", label, got)
		}
	}
	check("encrypted", false)

	// Hash must not be a plain SHA-256 of the text.
	var h string
	s.db.QueryRow(`SELECT hash FROM items WHERE kind='text'`).Scan(&h)
	plain := sha256hex(KindText + "\x00" + secret)
	if !strings.HasPrefix(h, "m:") || strings.Contains(h, plain) {
		t.Fatalf("hash %q", h)
	}

	if err := s.SetEncrypt(false); err != nil {
		t.Fatal(err)
	}
	check("decrypted", true)
	if _, created, _ := s.Add(text(secret), t0.Add(time.Minute)); created {
		t.Fatal("dedupe broken after switching off encryption")
	}
	if err := s.SetEncrypt(true); err != nil {
		t.Fatal(err)
	}
	check("re-encrypted", false)
	if _, created, _ := s.Add(text(secret), t0.Add(2*time.Minute)); created {
		t.Fatal("dedupe broken after switching on encryption")
	}
	items, _, _ := s.List(Query{Text: "horse"})
	if len(items) != 1 {
		t.Fatal("search after toggles")
	}
	f, err := s.Get(items[0].ID)
	if err != nil || f.Text != secret {
		t.Fatalf("round trip: %v %q", err, f.Text)
	}
	var enc int
	s.db.QueryRow(`SELECT COUNT(*) FROM items WHERE enc = 0`).Scan(&enc)
	if enc != 0 {
		t.Fatal("rows left unencrypted")
	}
}

func TestEncryptedRowsRejectWrongKeyAndTampering(t *testing.T) {
	s, path := newTestStore(t, true)
	id, _, _ := s.Add(text("top secret"), t0)
	s.Close()
	wrong, err := OpenStore(path, func() ([]byte, error) { return bytes.Repeat([]byte{9}, 32), nil })
	if err != nil {
		t.Fatal(err)
	}
	defer wrong.Close()
	if _, err := wrong.Get(id); err == nil {
		t.Fatal("wrong key decrypted the row")
	}
	// No key at all, reading encrypted rows must fail rather than show garbage.
	nokey, _ := OpenStore(path, func() ([]byte, error) { return nil, fmt.Errorf("denied") })
	defer nokey.Close()
	if _, _, err := nokey.List(Query{}); err == nil {
		t.Fatal("listing without a key succeeded")
	}
	// And a store with encryption on but no key must refuse to store plaintext.
	nokey.encrypt = true
	if _, _, err := nokey.Add(text("new"), t0); err == nil {
		t.Fatal("stored without a key")
	}
	if err := nokey.SetEncrypt(false); err == nil {
		t.Fatal("decrypting without a key succeeded")
	}
}

func TestSchemaHasNoCheckConstraint(t *testing.T) {
	s, _ := newTestStore(t, false)
	rows, err := s.db.Query(`SELECT sql FROM sqlite_master WHERE sql IS NOT NULL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var q string
		rows.Scan(&q)
		n++
		if strings.Contains(strings.ToUpper(q), "CHECK") {
			t.Fatalf("CHECK in schema: %s", q)
		}
	}
	if n == 0 {
		t.Fatal("no schema read")
	}
}
