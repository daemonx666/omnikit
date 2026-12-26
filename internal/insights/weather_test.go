package insights

import (
	"context"
	"errors"
	"io"
	"math"
	"net/http"
	"strings"
	"testing"
)

type weatherMock func(*http.Request) (*http.Response, error)

func (m weatherMock) RoundTrip(r *http.Request) (*http.Response, error) { return m(r) }
func weatherReply(status int, data string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(data))}
}
func TestWeatherCityLookup(t *testing.T) {
	for _, test := range []struct{ query, lang string }{{" 北京 ", "zh"}, {"Taipei & 台北", "zh"}, {"  New York ", "en"}} {
		cities, err := findCities(weatherMock(func(r *http.Request) (*http.Response, error) {
			q := r.URL.Query()
			if r.URL.Scheme != "https" || r.URL.Host != "geocoding-api.open-meteo.com" || q.Get("language") != test.lang || q.Get("name") != strings.TrimSpace(test.query) {
				t.Fatal("wrong request")
			}
			return weatherReply(200, `{"results":[{"name":"中心","latitude":0,"longitude":0,"admin1":"Test","country_code":"GB"},{"name":"Incomplete","latitude":30},{"name":"Invalid","latitude":100,"longitude":116}]}`), nil
		}), test.query)
		if err != nil || len(cities) != 1 || cities[0].Region != "Test" || cities[0].CountryCode != "GB" {
			t.Fatal(cities, err)
		}
	}
	empty, err := findCities(weatherMock(func(*http.Request) (*http.Response, error) {
		return weatherReply(200, `{"generationtime_ms":1.0}`), nil
	}), "no-such-city")
	if err != nil || empty == nil || len(empty) != 0 {
		t.Fatal(empty, err)
	}
}
func TestObservedWeatherZeroIsNotMissing(t *testing.T) {
	stub := weatherMock(func(r *http.Request) (*http.Response, error) {
		if r.URL.Query().Get("timezone") != "auto" || r.URL.Query().Get("latitude") != "39.90000" {
			t.Fatal("wrong coordinates or timezone")
		}
		return weatherReply(200, `{"timezone":"Asia/Shanghai","current":{"time":"2026-01-02T08:15","temperature_2m":0,"weather_code":0,"wind_speed_10m":0,"is_day":1}}`), nil
	})
	now, err := currentWeather(stub, 39.9, 116.4)
	if err != nil || now.Temperature != 0 || now.Wind != 0 || !now.Day || now.Timezone != "Asia/Shanghai" {
		t.Fatal(now, err)
	}
	for _, body := range []string{`{}`, `{"current":{"temperature_2m":null}}`, `{"error":true}`, `not JSON`, `null`} {
		_, err := currentWeather(weatherMock(func(*http.Request) (*http.Response, error) { return weatherReply(200, body), nil }), 0, 0)
		if !errors.Is(err, errWeatherData) {
			t.Fatal(body, err)
		}
	}
}
func TestWeatherTransportFailures(t *testing.T) {
	calls := 0
	mock := weatherMock(func(*http.Request) (*http.Response, error) {
		calls++
		response := weatherReply(302, "")
		response.Header.Set("Location", "https://example.org/other")
		return response, nil
	})
	for _, lat := range []float64{100, math.NaN(), math.Inf(1)} {
		if _, e := currentWeather(mock, lat, 0); !errors.Is(e, errWeatherData) {
			t.Fatal(e)
		}
	}
	if _, e := findCities(mock, " "); e == nil || calls != 0 {
		t.Fatal("attempted invalid request")
	}
	if _, e := currentWeather(mock, 34.5, 120.1); !errors.Is(e, errWeatherOffline) || calls != 1 {
		t.Fatal("followed redirect or disclosed coordinates", e)
	}
	if e := weatherJSON(mock, "https://example.org", nil, nil); !errors.Is(e, errWeatherOffline) || calls != 1 {
		t.Fatal("unexpected host requested")
	}
	_, e := currentWeather(weatherMock(func(*http.Request) (*http.Response, error) { return nil, context.DeadlineExceeded }), 1, 2)
	if !errors.Is(e, errWeatherTimeout) {
		t.Fatal(e)
	}
	_, e = findCities(weatherMock(func(*http.Request) (*http.Response, error) { return weatherReply(429, ""), nil }), "Paris")
	if !errors.Is(e, errWeatherQuota) {
		t.Fatal(e)
	}
}
