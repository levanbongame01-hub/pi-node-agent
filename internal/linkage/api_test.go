package linkage

import (
	"bytes"
	"context"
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


func TestAPIStatusAndPaginatedAgentsRequireCredential(t *testing.T) {
	manager := NewManager()
	code, _, _ := manager.NewPairingCode(time.Now())
	_, credential, err := manager.ApplyPairingWithCredential(code, "watch-status", "fcm-hidden", time.Now())
	if err != nil { t.Fatal(err) }
	api := NewAPI(manager, []string{testOrigin}, APIHooks{
		Status: func() any { return map[string]any{"agent_id":"agent-local","state":"online"} },
		Agents: func() []any { return []any{"agent-a","agent-b","agent-c"} },
		Network: func() any { return map[string]any{"connected_peers":2} },
	})
	unauthorized := apiRequest(api, http.MethodGet, "/api/v1/agents", "", "")
	if unauthorized.Code != http.StatusUnauthorized { t.Fatalf("unauthorized agents status=%d", unauthorized.Code) }

	page := apiRequest(api, http.MethodGet, "/api/v1/agents?offset=0&limit=2", "", credential)
	if page.Code != http.StatusOK { t.Fatalf("agents page status=%d body=%s", page.Code, page.Body.String()) }
	if !strings.Contains(page.Body.String(), "\"next_offset\":2") || !strings.Contains(page.Body.String(), "\"agent-a\"") || !strings.Contains(page.Body.String(), "\"agent-b\"") {
		t.Fatalf("unexpected page payload: %s", page.Body.String())
	}
	if strings.Contains(page.Body.String(), "fcm-hidden") { t.Fatal("FCM token leaked in agents response") }

	status := apiRequest(api, http.MethodGet, "/api/v1/status", "", credential)
	if status.Code != http.StatusOK || !strings.Contains(status.Body.String(), "agent-local") { t.Fatalf("status endpoint failed: %d %s", status.Code, status.Body.String()) }
	network := apiRequest(api, http.MethodGet, "/api/v1/network", "", credential)
	if network.Code != http.StatusOK || !strings.Contains(network.Body.String(), "connected_peers") { t.Fatalf("network endpoint failed: %d %s", network.Code, network.Body.String()) }
}

func TestAPIReadResponseIsLimitedToSixteenKiB(t *testing.T) {
	manager := NewManager()
	code, _, _ := manager.NewPairingCode(time.Now())
	_, credential, err := manager.ApplyPairingWithCredential(code, "watch-big", "fcm", time.Now())
	if err != nil { t.Fatal(err) }
	api := NewAPI(manager, []string{testOrigin}, APIHooks{
		Status: func() any { return strings.Repeat("x", maxAPIMessageBytes) },
	})
	rec := apiRequest(api, http.MethodGet, "/api/v1/status", "", credential)
	if rec.Code != http.StatusRequestEntityTooLarge { t.Fatalf("oversized response status=%d", rec.Code) }
}

func TestPairingCodeGenerationIsLoopbackOnly(t *testing.T) {
	api := NewAPI(NewManager(), []string{testOrigin})
	remote := httptest.NewRequest(http.MethodPost, "/api/v1/pairing/code", strings.NewReader("{}"))
	remote.RemoteAddr = "192.168.1.25:1234"
	remote.Header.Set("Origin", testOrigin)
	remoteRec := httptest.NewRecorder()
	api.ServeHTTP(remoteRec, remote)
	if remoteRec.Code != http.StatusForbidden { t.Fatalf("LAN client generated pairing code: %d", remoteRec.Code) }

	local := httptest.NewRequest(http.MethodPost, "/api/v1/pairing/code", strings.NewReader("{}"))
	local.RemoteAddr = "127.0.0.1:1234"
	local.Header.Set("Origin", testOrigin)
	localRec := httptest.NewRecorder()
	api.ServeHTTP(localRec, local)
	if localRec.Code != http.StatusOK { t.Fatalf("loopback code generation status=%d body=%s", localRec.Code, localRec.Body.String()) }
}

func TestAPIRaftPriorityRequiresCredentialAndCommitsThroughHook(t *testing.T) {
	manager := NewManager()
	code, _, _ := manager.NewPairingCode(time.Now())
	_, credential, err := manager.ApplyPairingWithCredential(code, "watch-raft", "fcm-hidden", time.Now())
	if err != nil { t.Fatal(err) }

	priority := []string{"agent-a", "agent-b"}
	committed := false
	api := NewAPI(manager, []string{testOrigin}, APIHooks{
		PriorityOrder: func() []string { return priority },
		BackupCandidate: func() string { return "agent-b" },
		SetPriorityOrder: func(_ context.Context, ids []string) error {
			committed = true
			priority = append([]string(nil), ids...)
			return nil
		},
	})
	body := `{"priority_order":["agent-b","agent-a"]}`
	unauthorized := apiRequest(api, http.MethodPost, "/api/v1/raft/priority", body, "")
	if unauthorized.Code != http.StatusUnauthorized { t.Fatalf("unauthorized priority update status=%d", unauthorized.Code) }

	updated := apiRequest(api, http.MethodPost, "/api/v1/raft/priority", body, credential)
	if updated.Code != http.StatusOK { t.Fatalf("priority update status=%d body=%s", updated.Code, updated.Body.String()) }
	if !committed || priority[0] != "agent-b" { t.Fatal("priority order was not passed to the Raft commit hook") }
	if !strings.Contains(updated.Body.String(), "agent-b") || !strings.Contains(updated.Body.String(), "backup_candidate_agent_id") {
		t.Fatalf("priority response missing committed order or backup candidate: %s", updated.Body.String())
	}
}
