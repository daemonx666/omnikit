package insights

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Only these fixed HTTPS origins receive weather requests. Search text is always
// a query parameter. Do not forward coordinates to another host on redirect.
// User-supplied URLs (feeds and articles) still go through publicClient.
const (
	geocodeEndpoint  = "https://geocoding-api.open-meteo.com/v1/search"
	forecastEndpoint = "https://api.open-meteo.com/v1/forecast"
)

var (
	errWeatherOffline = errors.New("WEATHER_UNAVAILABLE")
	errWeatherTimeout = errors.New("WEATHER_TIMEOUT")
	errWeatherQuota   = errors.New("WEATHER_RATE_LIMIT")
	errWeatherData    = errors.New("WEATHER_INVALID_DATA")
)

type City struct {
	Name        string  `json:"name"`
	Country     string  `json:"country"`
	CountryCode string  `json:"countryCode"`
	Region      string  `json:"region"`
	Latitude    float64 `json:"latitude"`
	Longitude   float64 `json:"longitude"`
}

type WeatherResult struct {
	Temperature float64 `json:"temperature"`
	Code        int     `json:"code"`
	Wind        float64 `json:"wind"`
	Time        string  `json:"time"`
	Timezone    string  `json:"timezone"`
	Day         bool    `json:"day"`
}

// Keep failure messages free of the query, coordinates and low-level URLs.
func weatherJSON(transport http.RoundTripper, endpoint string, params url.Values, dst any) error {
	if endpoint != geocodeEndpoint && endpoint != forecastEndpoint {
		return errWeatherOffline
	}
	client := http.Client{Transport: transport, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequest(http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		return errWeatherOffline
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "OmniKit/Weather")
	res, err := client.Do(req)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return errWeatherTimeout
		}
		return errWeatherOffline
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusTooManyRequests {
		return errWeatherQuota
	}
	if res.StatusCode != http.StatusOK {
		return errWeatherOffline
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxResponse+1))
	if err != nil {
		return errWeatherOffline
	}
	if len(b) > maxResponse || json.Unmarshal(b, dst) != nil {
		return errWeatherData
	}
	return nil
}

func validCoordinates(lat, lon float64) bool {
	return !math.IsNaN(lat) && !math.IsNaN(lon) && lat >= -90 && lat <= 90 && lon >= -180 && lon <= 180
}

func (s *Service) Cities(query string) ([]City, error) { return findCities(nil, query) }

func findCities(rt http.RoundTripper, query string) ([]City, error) {
	query = strings.TrimSpace(query)
	if n := len([]rune(query)); n < 2 || n > 100 {
		return nil, errors.New("WEATHER_QUERY_LENGTH")
	}
	language := "en"
	if strings.IndexFunc(query, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
		language = "zh"
	}
	args := url.Values{"name": {query}, "language": {language}, "count": {"12"}}
	var response struct {
		Error   bool `json:"error"`
		Results []struct {
			Name      string   `json:"name"`
			Country   string   `json:"country"`
			Code      string   `json:"country_code"`
			Region    string   `json:"admin1"`
			Latitude  *float64 `json:"latitude"`
			Longitude *float64 `json:"longitude"`
		} `json:"results"`
	}
	if err := weatherJSON(rt, geocodeEndpoint, args, &response); err != nil {
		return nil, err
	}
	if response.Error {
		return nil, errWeatherData
	}
	cities := make([]City, 0, len(response.Results))
	for _, c := range response.Results {
		if c.Latitude == nil || c.Longitude == nil || !validCoordinates(*c.Latitude, *c.Longitude) || strings.TrimSpace(c.Name) == "" {
			continue
		}
		cities = append(cities, City{Name: c.Name, Country: c.Country, CountryCode: c.Code, Region: c.Region, Latitude: *c.Latitude, Longitude: *c.Longitude})
	}
	return cities, nil
}

func (s *Service) Weather(lat, lon float64) (WeatherResult, error) {
	return currentWeather(nil, lat, lon)
}

func currentWeather(rt http.RoundTripper, lat, lon float64) (WeatherResult, error) {
	var out WeatherResult
	if !validCoordinates(lat, lon) {
		return out, errWeatherData
	}
	args := url.Values{
		"latitude":  {strconv.FormatFloat(lat, 'f', 5, 64)},
		"longitude": {strconv.FormatFloat(lon, 'f', 5, 64)},
		"timezone":  {"auto"},
		"current":   {"temperature_2m,weather_code,wind_speed_10m,is_day"},
	}
	var r struct {
		Error    bool   `json:"error"`
		Timezone string `json:"timezone"`
		Current  struct {
			Temperature *float64 `json:"temperature_2m"`
			Code        *int     `json:"weather_code"`
			Wind        *float64 `json:"wind_speed_10m"`
			Time        string   `json:"time"`
			Day         *int     `json:"is_day"`
		} `json:"current"`
	}
	if err := weatherJSON(rt, forecastEndpoint, args, &r); err != nil {
		return out, err
	}
	c := r.Current
	if r.Error || c.Temperature == nil || c.Code == nil || c.Wind == nil || c.Day == nil || r.Timezone == "" || *c.Wind < 0 || (*c.Day != 0 && *c.Day != 1) {
		return out, errWeatherData
	}
	if _, err := time.Parse("2006-01-02T15:04", c.Time); err != nil {
		return out, errWeatherData
	}
	return WeatherResult{Temperature: *c.Temperature, Code: *c.Code, Wind: *c.Wind, Time: c.Time, Timezone: r.Timezone, Day: *c.Day == 1}, nil
}
