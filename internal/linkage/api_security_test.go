package linkage

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAPIPreflightAllowsPrivateNetworkOnlyForAllowlistedOrigin(t *testing.T) {
	api := NewAPI(NewManager(), []string{testOrigin})
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/linkage/pair", nil)
	req.RemoteAddr = "192.168.1.25:1234"
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Access-Control-Request-Private-Network", "true")
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent { t.Fatalf("preflight status=%d", rec.Code) }
	if got := rec.Header().Get("Access-Control-Allow-Private-Network"); got != "true" {
		t.Fatalf("private network permission=%q, want true", got)
	}

	req = httptest.NewRequest(http.MethodOptions, "/api/v1/linkage/pair", nil)
	req.RemoteAddr = "192.168.1.25:1234"
	req.Header.Set("Origin", "https://untrusted.example")
	req.Header.Set("Access-Control-Request-Private-Network", "true")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden { t.Fatalf("untrusted preflight status=%d", rec.Code) }
	if rec.Header().Get("Access-Control-Allow-Private-Network") != "" {
		t.Fatal("untrusted origin received private-network permission")
	}
}

func TestAPIRateLimitResetsAfterWindow(t *testing.T) {
	api := NewAPI(NewManager(), []string{testOrigin}).(*API)
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	api.now = func() time.Time { return now }
	for i := 0; i < 30; i++ {
		rec := apiRequest(api, http.MethodGet, "/api/v1/not-found", "", "")
		if rec.Code != http.StatusNotFound { t.Fatalf("request %d status=%d, want 404", i+1, rec.Code) }
	}
	limited := apiRequest(api, http.MethodGet, "/api/v1/not-found", "", "")
	if limited.Code != http.StatusTooManyRequests { t.Fatalf("31st request status=%d, want 429", limited.Code) }

	now = now.Add(time.Minute)
	reset := apiRequest(api, http.MethodGet, "/api/v1/not-found", "", "")
	if reset.Code != http.StatusNotFound { t.Fatalf("request after rate window status=%d, want 404", reset.Code) }
}

func TestAPIPairEndpointRejectsPublicInternetAddress(t *testing.T) {
	manager := NewManager()
	code, _, err := manager.NewPairingCode(time.Now())
	if err != nil { t.Fatal(err) }
	api := NewAPI(manager, []string{testOrigin})
	body := `{"code":"` + code + `","watch_id":"watch-public","fcm_token":"fcm-public"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/linkage/pair", strings.NewReader(body))
	req.RemoteAddr = "8.8.8.8:1234"
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden { t.Fatalf("public internet pairing status=%d", rec.Code) }
	if manager.Snapshot().Linked { t.Fatal("public internet request unexpectedly linked the Agent") }
}

func TestAPIPairingRejectsUnknownAndTrailingJSON(t *testing.T) {
	for _, body := range []string{
		`{"code":"12345678","watch_id":"watch","fcm_token":"token","unexpected":true}`,
		`{"code":"12345678","watch_id":"watch","fcm_token":"token"} {}`,
	} {
		api := NewAPI(NewManager(), []string{testOrigin})
		rec := apiRequest(api, http.MethodPost, "/api/v1/linkage/pair", body, "")
		if rec.Code != http.StatusBadRequest { t.Fatalf("invalid JSON body accepted: status=%d body=%s", rec.Code, rec.Body.String()) }
	}
}
