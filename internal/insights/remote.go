package insights

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const maxResponse = 2 << 20

// publicClient checks every connection, including redirects, against resolved public IPs.
func publicClient() *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	transport := &http.Transport{Proxy: nil, DialContext: func(ctx context.Context, network, address string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(address)
		if err != nil {
			return nil, err
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, errors.New("no addresses")
		}
		for _, ip := range ips {
			if !publicIP(ip.IP) {
				return nil, errors.New("private or special address blocked")
			}
		}
		return dialer.DialContext(ctx, network, net.JoinHostPort(ips[0].IP.String(), port))
	}}
	return &http.Client{Timeout: 12 * time.Second, Transport: transport, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 3 {
			return errors.New("too many redirects")
		}
		return validURL(req.URL)
	}}
}

// Reject special-use ranges that net.IP.IsGlobalUnicast also includes.
func publicIP(ip net.IP) bool {
	a, ok := netip.AddrFromSlice(ip)
	if !ok {
		return false
	}
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsMulticast() || a.IsUnspecified() {
		return false
	}
	for _, raw := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001:db8::/32", "2001::/23", "64:ff9b::/96", "64:ff9b:1::/48", "2002::/16", "100::/64"} {
		if netip.MustParsePrefix(raw).Contains(a) {
			return false
		}
	}
	return true
}

func validURL(u *url.URL) error {
	if (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil {
		return errors.New("invalid HTTP URL")
	}
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") {
		return errors.New("local hostname blocked")
	}
	if ip := net.ParseIP(host); ip != nil && !publicIP(ip) {
		return errors.New("private or special address blocked")
	}
	return nil
}
func fetch(raw string) ([]byte, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if err = validURL(u); err != nil {
		return nil, err
	}
	client := publicClient()
	defer client.CloseIdleConnections()
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "OmniKit/1.0")
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxResponse {
		return nil, errors.New("response too large")
	}
	return b, nil
}

type Article struct {
	Title       string `json:"title"`
	Link        string `json:"link"`
	Description string `json:"description"`
	Published   string `json:"published"`
	Source      string `json:"source"`
}
type rssDocument struct {
	Channel struct {
		Title string `xml:"title"`
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			Published   string `xml:"pubDate"`
		} `xml:"item"`
	} `xml:"channel"`
	Title   string `xml:"title"`
	Entries []struct {
		Title string `xml:"title"`
		Links []struct {
			Href string `xml:"href,attr"`
			Rel  string `xml:"rel,attr"`
		} `xml:"link"`
		Summary   string `xml:"summary"`
		Published string `xml:"published"`
		Updated   string `xml:"updated"`
	} `xml:"entry"`
}

func safeLink(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || validURL(u) != nil {
		return ""
	}
	return u.String()
}

// Feed fetches a user-enabled RSS or Atom source and returns plain text fields.
func (s *Service) Feed(address string) ([]Article, error) {
	b, err := fetch(address)
	if err != nil {
		return nil, err
	}
	return parseFeed(b)
}

func parseFeed(b []byte) ([]Article, error) {
	var doc rssDocument
	if err := xml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	out := make([]Article, 0)
	for _, item := range doc.Channel.Items {
		out = append(out, Article{item.Title, safeLink(item.Link), item.Description, item.Published, doc.Channel.Title})
		if len(out) >= 200 {
			return out, nil
		}
	}
	for _, item := range doc.Entries {
		link := ""
		for _, l := range item.Links {
			if l.Rel == "" || l.Rel == "alternate" {
				link = safeLink(l.Href)
				if link != "" {
					break
				}
			}
		}
		date := item.Published
		if date == "" {
			date = item.Updated
		}
		out = append(out, Article{item.Title, link, item.Summary, date, doc.Title})
		if len(out) >= 200 {
			break
		}
	}
	return out, nil
}

type City struct {
	Name      string  `json:"name"`
	Country   string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (s *Service) Cities(query string) ([]City, error) {
	if len([]rune(strings.TrimSpace(query))) < 2 {
		return nil, errors.New("enter at least two characters")
	}
	b, err := fetch("https://geocoding-api.open-meteo.com/v1/search?count=10&name=" + url.QueryEscape(query))
	if err != nil {
		return nil, err
	}
	var r struct {
		Results []City `json:"results"`
	}
	err = json.Unmarshal(b, &r)
	return r.Results, err
}

type WeatherResult struct {
	Temperature float64 `json:"temperature"`
	Code        int     `json:"code"`
	Wind        float64 `json:"wind"`
	Time        string  `json:"time"`
}

func (s *Service) Weather(lat, lon float64) (WeatherResult, error) {
	var out WeatherResult
	if lat < -90 || lat > 90 || lon < -180 || lon > 180 {
		return out, errors.New("invalid coordinates")
	}
	address := fmt.Sprintf("https://api.open-meteo.com/v1/forecast?latitude=%s&longitude=%s&current=temperature_2m,weather_code,wind_speed_10m", strconv.FormatFloat(lat, 'f', 5, 64), strconv.FormatFloat(lon, 'f', 5, 64))
	b, err := fetch(address)
	if err != nil {
		return out, err
	}
	var r struct {
		Current struct {
			Temperature float64 `json:"temperature_2m"`
			Code        int     `json:"weather_code"`
			Wind        float64 `json:"wind_speed_10m"`
			Time        string  `json:"time"`
		} `json:"current"`
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return out, err
	}
	return WeatherResult{r.Current.Temperature, r.Current.Code, r.Current.Wind, r.Current.Time}, nil
}

type Quote struct {
	Symbol string `json:"symbol"`
	Date   string `json:"date"`
	Close  string `json:"close"`
}

func (s *Service) Quote(symbol string) (Quote, error) {
	symbol = strings.ToLower(strings.TrimSpace(symbol))
	if len(symbol) == 0 || len(symbol) > 24 {
		return Quote{}, errors.New("invalid symbol")
	}
	for _, r := range symbol {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '.' || r == '-' || r == '_') {
			return Quote{}, errors.New("invalid symbol")
		}
	}
	b, err := fetch("https://stooq.com/q/l/?s=" + url.QueryEscape(symbol) + "&f=sd2c&h&e=csv")
	if err != nil {
		return Quote{}, err
	}
	return parseQuote(b)
}

func parseQuote(b []byte) (Quote, error) {
	rows, err := csv.NewReader(strings.NewReader(string(b))).ReadAll()
	if err != nil {
		return Quote{}, err
	}
	if len(rows) < 2 || len(rows[1]) < 3 || rows[1][2] == "N/D" {
		return Quote{}, errors.New("quote unavailable")
	}
	return Quote{rows[1][0], rows[1][1], rows[1][2]}, nil
}

// ArticleText fetches a user-selected article and extracts visible text without executing content.
func (s *Service) ArticleText(address string) (string, error) {
	b, err := fetch(address)
	if err != nil {
		return "", err
	}
	root, err := html.Parse(strings.NewReader(string(b)))
	if err != nil {
		return "", err
	}
	var text strings.Builder
	var walk func(*html.Node, bool)
	walk = func(n *html.Node, skip bool) {
		if n.Type == html.ElementNode {
			switch strings.ToLower(n.Data) {
			case "script", "style", "noscript", "svg", "nav", "footer", "header":
				skip = true
			}
		}
		if !skip && n.Type == html.TextNode {
			part := strings.TrimSpace(n.Data)
			if part != "" && text.Len() < 200000 {
				text.WriteString(part)
				text.WriteByte('\n')
			}
		}
		for c := n.FirstChild; c != nil && text.Len() < 200000; c = c.NextSibling {
			walk(c, skip)
		}
	}
	walk(root, false)
	result := text.String()
	if len(result) > 200000 {
		result = strings.ToValidUTF8(result[:200000], "")
	}
	if strings.TrimSpace(result) == "" {
		return "", errors.New("no readable text found")
	}
	return result, nil
}
