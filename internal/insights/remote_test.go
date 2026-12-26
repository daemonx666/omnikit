package insights

import (
	"net"
	"net/url"
	"testing"
)

func TestPublicIP(t *testing.T) {
	for _, tc := range []struct {
		address string
		public  bool
	}{
		{"127.0.0.1", false}, {"10.0.0.1", false}, {"169.254.169.254", false}, {"100.64.1.1", false}, {"::1", false}, {"::ffff:192.168.1.1", false}, {"64:ff9b::a00:1", false}, {"8.8.8.8", true}, {"2606:4700:4700::1111", true},
	} {
		t.Run(tc.address, func(t *testing.T) {
			if got := publicIP(net.ParseIP(tc.address)); got != tc.public {
				t.Errorf("publicIP(%s) = %v", tc.address, got)
			}
		})
	}
}
func TestValidURL(t *testing.T) {
	for _, tc := range []struct {
		raw   string
		valid bool
	}{
		{"https://example.com/feed", true}, {"file:///etc/passwd", false}, {"http://localhost/a", false}, {"http://127.0.0.1/a", false}, {"https://user:pass@example.com/", false},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			u, err := url.Parse(tc.raw)
			if err != nil {
				t.Fatal(err)
			}
			if got := validURL(u) == nil; got != tc.valid {
				t.Errorf("validURL(%s) = %v", tc.raw, got)
			}
		})
	}
}
func TestParseFeed(t *testing.T) {
	for _, tc := range []struct{ name, doc, title, link string }{
		{"rss", `<rss><channel><title>Source</title><item><title>First</title><link>https://example.com/one</link></item></channel></rss>`, "First", "https://example.com/one"},
		{"atom", `<feed xmlns="http://www.w3.org/2005/Atom"><title>Source</title><entry><title>Second</title><link href="https://example.com/two"/><updated>2026-12-16T00:00:00Z</updated></entry></feed>`, "Second", "https://example.com/two"},
		{"unsafe link", `<rss><channel><item><title>Third</title><link>javascript:alert(1)</link></item></channel></rss>`, "Third", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseFeed([]byte(tc.doc))
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 1 || got[0].Title != tc.title || got[0].Link != tc.link {
				t.Fatalf("unexpected feed: %+v", got)
			}
		})
	}
	if _, err := parseFeed([]byte("<rss>")); err == nil {
		t.Error("malformed XML accepted")
	}
}
func TestParseQuote(t *testing.T) {
	q, err := parseQuote([]byte("Symbol,Date,Close\nAAPL.US,2026-12-15,123.45\n"))
	if err != nil || q.Symbol != "AAPL.US" || q.Date != "2026-12-15" || q.Close != "123.45" {
		t.Fatalf("quote=%+v err=%v", q, err)
	}
	if _, err := parseQuote([]byte("Symbol,Date,Close\nNONE,N/D,N/D\n")); err == nil {
		t.Error("missing quote accepted")
	}
}
