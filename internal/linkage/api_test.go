package linkage

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const testOrigin = "https://watch.example.test"

func apiRequest(handler http.Handler, method, path, body, credential string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.RemoteAddr = "192.168.1.25:45678"
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Content-Type", "application/json")
	if credential != "" {
		req.Header.Set("Authorization", "Bearer "+credential)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func TestAPIPairingIssuesOneTimeCredentialAndStatusHidesSecrets(t *testing.T) {
	manager := NewManager()
	api := NewAPI(manager, []string{testOrigin})
	code, _, err := manager.NewPairingCode(time.Now())
	if err != nil { t.Fatal(err) }
	body, _ := json.Marshal(pairRequest{Code: code, WatchID: "watch-a", FCMToken: "fcm-private"})
	pair := apiRequest(api, http.MethodPost, "/api/v1/linkage/pair", string(body), "")
	if pair.Code != http.StatusOK { t.Fatalf("pair status=%d body=%s", pair.Code, pair.Body.String()) }
	var paired apiResponse
	if err := json.Unmarshal(pair.Body.Bytes(), &paired); err != nil { t.Fatal(err) }
	if !paired.OK || len(paired.Credential) != 64 { t.Fatalf("credential not issued: %+v", paired) }
	if strings.Contains(pair.Body.String(), "fcm-private") { t.Fatal("FCM token leaked in response") }

	status := apiRequest(api, http.MethodGet, "/api/v1/linkage/status", "", paired.Credential)
	if status.Code != http.StatusOK { t.Fatalf("status=%d body=%s", status.Code, status.Body.String()) }
	if strings.Contains(status.Body.String(), "watch-a") || strings.Contains(status.Body.String(), "fcm-private") {
		t.Fatal("status response exposed linkage secrets")
	}
	replay := apiRequest(api, http.MethodPost, "/api/v1/linkage/pair", string(body), "")
	if replay.Code != http.StatusUnauthorized { t.Fatalf("pairing code replay status=%d", replay.Code) }
}

func TestAPIUpdateRequiresAndRotatesCredential(t *testing.T) {
	manager := NewManager()
	api := NewAPI(manager, []string{testOrigin})
	code, _, _ := manager.NewPairingCode(time.Now())
	_, credential, err := manager.ApplyPairingWithCredential(code, "watch-a", "fcm-a", time.Now())
	if err != nil { t.Fatal(err) }
	body, _ := json.Marshal(updateRequest{WatchID: "watch-a", FCMToken: "fcm-b"})
	unauthorized := apiRequest(api, http.MethodPost, "/api/v1/linkage/update", string(body), "wrong")
	if unauthorized.Code != http.StatusUnauthorized { t.Fatalf("unauthorized update status=%d", unauthorized.Code) }
	updated := apiRequest(api, http.MethodPost, "/api/v1/linkage/update", string(body), credential)
	if updated.Code != http.StatusOK { t.Fatalf("update status=%d body=%s", updated.Code, updated.Body.String()) }
	var result apiResponse
	if err := json.Unmarshal(updated.Body.Bytes(), &result); err != nil { t.Fatal(err) }
	if result.Credential == "" || result.Credential == credential { t.Fatal("credential was not rotated") }
	oldStatus := apiRequest(api, http.MethodGet, "/api/v1/linkage/status", "", credential)
	if oldStatus.Code != http.StatusUnauthorized { t.Fatal("old credential remained valid after rotation") }
	if !manager.AuthenticateCredential(result.Credential) { t.Fatal("new credential is not valid") }
	if manager.FCMToken() != "fcm-b" { t.Fatal("FCM token update did not apply") }
}

func TestAPIPairingIsLANOnlyAndOriginAllowlisted(t *testing.T) {
	manager := NewManager()
	api := NewAPI(manager, []string{testOrigin})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pairing/code", bytes.NewBufferString("{}"))
	req.RemoteAddr = "8.8.8.8:1234"
	req.Header.Set("Origin", testOrigin)
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden { t.Fatalf("public IP pairing status=%d", rec.Code) }

	req = httptest.NewRequest(http.MethodPost, "/api/v1/pairing/code", bytes.NewBufferString("{}"))
	req.RemoteAddr = "192.168.1.25:1234"
	req.Header.Set("Origin", "https://attacker.example")
	rec = httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden { t.Fatalf("untrusted origin status=%d", rec.Code) }
}

func TestAPIBodyLimit(t *testing.T) {
	manager := NewManager()
	api := NewAPI(manager, []string{testOrigin})
	large := `{"code":"` + strings.Repeat("x", maxAPIMessageBytes) + `","watch_id":"w","fcm_token":"t"}`
	rec := apiRequest(api, http.MethodPost, "/api/v1/linkage/pair", large, "")
	if rec.Code != http.StatusBadRequest { t.Fatalf("oversized body status=%d", rec.Code) }
}

func TestAPIDoesNotAllowWildcardOrigin(t *testing.T) {
	manager := NewManager()
	api := NewAPI(manager, []string{"*"})
	rec := apiRequest(api, http.MethodGet, "/api/v1/linkage/status", "", "")
	if rec.Code != http.StatusForbidden { t.Fatalf("wildcard origin accepted: %d", rec.Code) }
}
