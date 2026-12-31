package linkage

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxAPIMessageBytes = 16 * 1024

type API struct {
	manager *Manager
	origins map[string]struct{}
	mu sync.Mutex
	linkageMu sync.Mutex
	limits map[string]rateWindow
	now func() time.Time
	hooks APIHooks
}

type APIHooks struct {
	OnLinked func(string, string)
	Status func() any
	Agents func() []any
	Network func() any
	PriorityOrder func() []string
	BackupCandidate func() string
	SetPriorityOrder func(context.Context, []string) error
}

type rateWindow struct {
	start time.Time
	count int
}

type pairRequest struct {
	Code string `json:"code"`
	WatchID string `json:"watch_id"`
	FCMToken string `json:"fcm_token"`
}

type updateRequest struct {
	WatchID string `json:"watch_id"`
	FCMToken string `json:"fcm_token"`
}

type priorityOrderRequest struct {
	PriorityOrder []string `json:"priority_order"`
}

type apiResponse struct {
	OK bool `json:"ok"`
	Error string `json:"error,omitempty"`
	PairingCode string `json:"pairing_code,omitempty"`
	ExpiresAt time.Time `json:"expires_at,omitempty"`
	Credential string `json:"credential,omitempty"`
	NetworkID string `json:"network_id,omitempty"`
	Version uint64 `json:"version,omitempty"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
	Linked bool `json:"linked"`
}

func NewAPI(manager *Manager, allowedOrigins []string, hooks ...APIHooks) http.Handler {
	originSet := make(map[string]struct{}, len(allowedOrigins))
	for _, origin := range allowedOrigins {
		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		if origin != "" && origin != "*" {
			originSet[origin] = struct{}{}
		}
	}
	api := &API{manager: manager, origins: originSet, limits: make(map[string]rateWindow), now: time.Now}
	if len(hooks) > 0 { api.hooks = hooks[0] }
	return api
}

func (a *API) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if a.manager == nil {
		writeAPI(w, http.StatusServiceUnavailable, apiResponse{Error: "service unavailable"})
		return
	}
	origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
	if origin == "" {
		writeAPI(w, http.StatusForbidden, apiResponse{Error: "origin required"})
		return
	}
	if _, ok := a.origins[origin]; !ok {
		writeAPI(w, http.StatusForbidden, apiResponse{Error: "origin not allowed"})
		return
	}
	w.Header().Set("Vary", "Origin")
	w.Header().Set("Access-Control-Allow-Origin", origin)
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
	if strings.EqualFold(r.Header.Get("Access-Control-Request-Private-Network"), "true") { w.Header().Set("Access-Control-Allow-Private-Network", "true") }
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	ip := clientIP(r)
	if ip == "" || !a.allow(ip, 30, time.Minute) {
		writeAPI(w, http.StatusTooManyRequests, apiResponse{Error: "rate limit exceeded"})
		return
	}

	switch r.URL.Path {
	case "/api/v1/pairing/code":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		if !isLoopbackIP(ip) {
			writeAPI(w, http.StatusForbidden, apiResponse{Error: "pairing code generation is local-control only"})
			return
		}
		if !a.allow(ip+":pairing-code", 3, time.Minute) {
			writeAPI(w, http.StatusTooManyRequests, apiResponse{Error: "pairing code rate limit exceeded"})
			return
		}
		code, expires, err := a.manager.NewPairingCode(a.now())
		if err != nil {
			writeAPI(w, http.StatusInternalServerError, apiResponse{Error: "could not create pairing code"})
			return
		}
		writeAPI(w, http.StatusOK, apiResponse{OK: true, PairingCode: code, ExpiresAt: expires})
	case "/api/v1/linkage/pair":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		if !isPrivateIP(ip) {
			writeAPI(w, http.StatusForbidden, apiResponse{Error: "initial pairing is LAN-only"})
			return
		}
		var req pairRequest
		if !decodeAPI(w, r, &req) {
			return
		}
		a.linkageMu.Lock()
		defer a.linkageMu.Unlock()
		snapshot, credential, err := a.manager.ApplyPairingWithCredential(req.Code, req.WatchID, req.FCMToken, a.now())
		if err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, ErrPairingLocked) {
				status = http.StatusLocked
			} else if errors.Is(err, ErrInvalidLinkage) {
				status = http.StatusBadRequest
			}
			writeAPI(w, status, apiResponse{Error: "pairing rejected"})
			return
		}
		if a.hooks.OnLinked != nil { a.hooks.OnLinked(snapshot.NetworkID, a.manager.FCMToken()) }
		writeAPI(w, http.StatusOK, apiResponse{OK: true, Credential: credential, NetworkID: snapshot.NetworkID, Version: snapshot.Version, UpdatedAt: snapshot.UpdatedAt, Linked: snapshot.Linked})
	case "/api/v1/linkage/update":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		credential, ok := bearer(r)
		if !ok {
			writeAPI(w, http.StatusUnauthorized, apiResponse{Error: "unauthorized"})
			return
		}
		var req updateRequest
		if !decodeAPI(w, r, &req) {
			return
		}
		a.linkageMu.Lock()
		defer a.linkageMu.Unlock()
		snapshot, nextCredential, err := a.manager.ReplaceAuthorized(credential, req.WatchID, req.FCMToken, a.now())
		if err != nil {
			status := http.StatusUnauthorized
			if errors.Is(err, ErrInvalidLinkage) {
				status = http.StatusBadRequest
			}
			writeAPI(w, status, apiResponse{Error: "update rejected"})
			return
		}
		if a.hooks.OnLinked != nil { a.hooks.OnLinked(snapshot.NetworkID, a.manager.FCMToken()) }
		writeAPI(w, http.StatusOK, apiResponse{OK: true, Credential: nextCredential, NetworkID: snapshot.NetworkID, Version: snapshot.Version, UpdatedAt: snapshot.UpdatedAt, Linked: snapshot.Linked})
	case "/api/v1/raft/priority":
		if r.Method != http.MethodPost {
			methodNotAllowed(w)
			return
		}
		credential, ok := bearer(r)
		if !ok || !a.manager.AuthenticateCredential(credential) {
			writeAPI(w, http.StatusUnauthorized, apiResponse{Error: "unauthorized"})
			return
		}
		var req priorityOrderRequest
		if !decodeAPI(w, r, &req) { return }
		if a.hooks.SetPriorityOrder == nil {
			writeAPI(w, http.StatusServiceUnavailable, apiResponse{Error: "Raft priority updates unavailable"})
			return
		}
		if err := a.hooks.SetPriorityOrder(r.Context(), req.PriorityOrder); err != nil {
			writeAPI(w, http.StatusConflict, apiResponse{Error: "priority order was not committed by Raft"})
			return
		}
		var order []string
		var backup string
		if a.hooks.PriorityOrder != nil { order = a.hooks.PriorityOrder() }
		if a.hooks.BackupCandidate != nil { backup = a.hooks.BackupCandidate() }
		writeLimitedJSON(w, map[string]any{"ok": true, "priority_order": order, "backup_candidate_agent_id": backup})
	case "/api/v1/status", "/api/v1/agents", "/api/v1/network":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		credential, ok := bearer(r)
		if !ok || !a.manager.AuthenticateCredential(credential) {
			writeAPI(w, http.StatusUnauthorized, apiResponse{Error: "unauthorized"})
			return
		}
		switch r.URL.Path {
		case "/api/v1/status":
			var value any
			if a.hooks.Status != nil { value = a.hooks.Status() }
			writeLimitedJSON(w, map[string]any{"ok": true, "status": value})
		case "/api/v1/network":
			var value any
			if a.hooks.Network != nil { value = a.hooks.Network() }
			writeLimitedJSON(w, map[string]any{"ok": true, "network": value})
		case "/api/v1/agents":
			all := []any{}
			if a.hooks.Agents != nil { all = a.hooks.Agents() }
			offset, limit := 0, 32
			var err1, err2 error
			if raw := r.URL.Query().Get("offset"); raw != "" { offset, err1 = strconv.Atoi(raw) }
			if raw := r.URL.Query().Get("limit"); raw != "" { limit, err2 = strconv.Atoi(raw) }
			if err1 != nil || err2 != nil || offset < 0 || offset > len(all) || limit < 1 || limit > 32 {
				writeAPI(w, http.StatusBadRequest, apiResponse{Error: "invalid pagination"})
				return
			}
			end := offset + limit
			if end > len(all) { end = len(all) }
			var next any
			if end < len(all) { next = end }
			writeLimitedJSON(w, map[string]any{"ok": true, "agents": all[offset:end], "offset": offset, "next_offset": next})
		}
		return
	case "/api/v1/linkage/status":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		credential, ok := bearer(r)
		if !ok || !a.manager.AuthenticateCredential(credential) {
			writeAPI(w, http.StatusUnauthorized, apiResponse{Error: "unauthorized"})
			return
		}
		s := a.manager.Snapshot()
		writeAPI(w, http.StatusOK, apiResponse{OK: true, NetworkID: s.NetworkID, Version: s.Version, UpdatedAt: s.UpdatedAt, Linked: s.Linked})
	default:
		http.NotFound(w, r)
	}
}

func (a *API) allow(key string, limit int, window time.Duration) bool {
	now := a.now()
	a.mu.Lock()
	defer a.mu.Unlock()
	if len(a.limits) > 2048 {
		for k, v := range a.limits { if now.Sub(v.start) > 2*time.Minute { delete(a.limits, k) } }
	}
	if _, exists := a.limits[key]; !exists && len(a.limits) >= 4096 { return false }
	entry := a.limits[key]
	if entry.start.IsZero() || now.Sub(entry.start) >= window || now.Before(entry.start) {
		entry = rateWindow{start: now}
	}
	entry.count++
	a.limits[key] = entry
	return entry.count <= limit
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	return strings.Trim(host, "[]")
}

func isPrivateIP(raw string) bool {
	ip := net.ParseIP(raw)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast())
}

func isLoopbackIP(raw string) bool {
	ip := net.ParseIP(raw)
	return ip != nil && ip.IsLoopback()
}

func bearer(r *http.Request) (string, bool) {
	const prefix = "Bearer "
	value := r.Header.Get("Authorization")
	if !strings.HasPrefix(value, prefix) {
		return "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(value, prefix))
	return token, token != ""
}

func decodeAPI(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxAPIMessageBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeAPI(w, http.StatusBadRequest, apiResponse{Error: "invalid request"})
		return false
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		writeAPI(w, http.StatusBadRequest, apiResponse{Error: "invalid request"})
		return false
	}
	return true
}

func writeLimitedJSON(w http.ResponseWriter, value any) {
	body, err := json.Marshal(value)
	if err != nil {
		writeAPI(w, http.StatusInternalServerError, apiResponse{Error: "could not encode response"})
		return
	}
	if len(body) > maxAPIMessageBytes {
		writeAPI(w, http.StatusRequestEntityTooLarge, apiResponse{Error: "response exceeds 16 KiB; request a smaller page"})
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(append(body, '\n'))
}

func writeAPI(w http.ResponseWriter, status int, response apiResponse) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(response)
}

func methodNotAllowed(w http.ResponseWriter) {
	writeAPI(w, http.StatusMethodNotAllowed, apiResponse{Error: "method not allowed"})
}
