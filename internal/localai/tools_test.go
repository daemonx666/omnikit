package localai

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestReadMCPResponse(t *testing.T) {
	body := "event: message\ndata: {\"jsonrpc\":\"2.0\",\"method\":\"notice\"}\n\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"ok\":true}}\n\n"
	got, err := readMCPResponse(strings.NewReader(body), "text/event-stream", "2")
	if err != nil || string(got.Result) != `{"ok":true}` {
		t.Fatalf("response=%s error=%v", got.Result, err)
	}
	if _, err = readMCPResponse(strings.NewReader(`{"jsonrpc":"2.0","id":3,"result":{}}`), "application/json", "2"); err == nil {
		t.Fatal("accepted wrong id")
	}
}
func TestMCPListSession(t *testing.T) {
	var methods []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Method string `json:"method"`
		}
		if json.NewDecoder(r.Body).Decode(&req) != nil {
			t.Error("bad request")
			return
		}
		methods = append(methods, req.Method)
		if req.Method != "initialize" && r.Header.Get("Mcp-Session-Id") != "session" {
			t.Error("missing session")
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "session")
			fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26"}}`)
		case "notifications/initialized":
			w.WriteHeader(http.StatusAccepted)
		case "tools/list":
			w.Header().Set("Content-Type", "text/event-stream")
			fmt.Fprint(w, "data: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"tools\":[]}}\n\n")
		}
	}))
	defer server.Close()
	got, err := (&Service{}).MCPList(server.URL)
	if err != nil || got != `{"tools":[]}` {
		t.Fatalf("got=%s err=%v", got, err)
	}
	if strings.Join(methods, ",") != "initialize,notifications/initialized,tools/list" {
		t.Fatalf("methods %v", methods)
	}
}
func TestMCPRejectsRedirect(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed redirect") }))
	defer target.Close()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, http.StatusFound) }))
	defer server.Close()
	if _, err := (&Service{}).MCPList(server.URL); err == nil {
		t.Fatal("accepted redirect")
	}
}
