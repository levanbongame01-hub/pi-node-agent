// Package linkage manages the WebApp-provided identity shared by one user's Agents.
package linkage

import (
 "crypto/rand"
 "crypto/sha256"
 "crypto/subtle"
 "math/big"
 "encoding/hex"
 "errors"
 "fmt"
 "strings"
 "sync"
 "time"
)

const (
 PairingCodeDigits = 8
 PairingCodeTTL = 5 * time.Minute
 MaxPairingAttempts = 5
)

var (
 ErrPairingUnavailable = errors.New("pairing code unavailable or expired")
 ErrPairingLocked = errors.New("pairing code locked; generate a new code")
 ErrInvalidLinkage = errors.New("watch ID and FCM token are required")
)

type Snapshot struct {
 NetworkID string
 Version uint64
 UpdatedAt time.Time
 Linked bool
}

type Manager struct {
 mu sync.RWMutex
 codeHash [sha256.Size]byte
 codeExpires time.Time
 attempts int
 codeActive bool
 watchID string
 fcmToken string
 credentialHash [sha256.Size]byte
 credentialActive bool
 networkID string
 version uint64
 updatedAt time.Time
}

func NewManager() *Manager { return &Manager{} }

// NewPairingCode creates a cryptographically random, one-time eight-digit code.
// Only the hash is retained; plaintext is returned for local display.
func (m *Manager) NewPairingCode(now time.Time) (string, time.Time, error) {
 value, err := rand.Int(rand.Reader, big.NewInt(100000000))
 if err != nil { return "", time.Time{}, fmt.Errorf("generate pairing code: %w", err) }
 code := fmt.Sprintf("%08d", value.Int64())
 hash := sha256.Sum256([]byte(code))
 expires := now.Add(PairingCodeTTL)
 m.mu.Lock()
 defer m.mu.Unlock()
 m.codeHash, m.codeExpires, m.attempts, m.codeActive = hash, expires, 0, true
 return code, expires, nil
}

// ApplyPairing preserves the core-only API for internal tests and callers.
func (m *Manager) ApplyPairing(code, watchID, fcmToken string, now time.Time) (Snapshot, error) {
 snapshot, _, err := m.ApplyPairingWithCredential(code, watchID, fcmToken, now)
 return snapshot, err
}

// ApplyPairingWithCredential consumes the one-time code and returns a random bearer credential once.
func (m *Manager) ApplyPairingWithCredential(code, watchID, fcmToken string, now time.Time) (Snapshot, string, error) {
 watchID, fcmToken = strings.TrimSpace(watchID), strings.TrimSpace(fcmToken)
 if watchID == "" || fcmToken == "" { return Snapshot{}, "", ErrInvalidLinkage }
 m.mu.Lock()
 defer m.mu.Unlock()
 if !m.codeActive || !now.Before(m.codeExpires) { m.codeActive = false; return Snapshot{}, "", ErrPairingUnavailable }
 if m.attempts >= MaxPairingAttempts { m.codeActive = false; return Snapshot{}, "", ErrPairingLocked }
 candidate := sha256.Sum256([]byte(code))
 if len(code) != PairingCodeDigits || subtle.ConstantTimeCompare(candidate[:], m.codeHash[:]) != 1 {
  m.attempts++
  if m.attempts >= MaxPairingAttempts { m.codeActive = false; return Snapshot{}, "", ErrPairingLocked }
  return Snapshot{}, "", ErrPairingUnavailable
 }
 credential, err := newCredential()
 if err != nil { return Snapshot{}, "", err }
 m.installLocked(watchID, fcmToken, now)
 m.setCredentialLocked(credential)
 m.codeActive = false
 return m.snapshotLocked(), credential, nil
}

// Replace updates values after the future WebApp API has authenticated the caller.
func (m *Manager) Replace(watchID, fcmToken string, now time.Time) (Snapshot, error) {
 watchID, fcmToken = strings.TrimSpace(watchID), strings.TrimSpace(fcmToken)
 if watchID == "" || fcmToken == "" { return Snapshot{}, ErrInvalidLinkage }
 m.mu.Lock()
 defer m.mu.Unlock()
 m.installLocked(watchID, fcmToken, now)
 return m.snapshotLocked(), nil
}

// ReplaceAuthorized atomically validates the current credential, installs the
// new Watch ID/FCM token pair, and rotates the bearer credential.
func (m *Manager) ReplaceAuthorized(currentCredential, watchID, fcmToken string, now time.Time) (Snapshot, string, error) {
 watchID, fcmToken = strings.TrimSpace(watchID), strings.TrimSpace(fcmToken)
 if watchID == "" || fcmToken == "" { return Snapshot{}, "", ErrInvalidLinkage }
 credential, err := newCredential()
 if err != nil { return Snapshot{}, "", err }
 candidate := sha256.Sum256([]byte(currentCredential))
 m.mu.Lock()
 defer m.mu.Unlock()
 if !m.credentialActive || subtle.ConstantTimeCompare(candidate[:], m.credentialHash[:]) != 1 {
  return Snapshot{}, "", ErrUnauthorized
 }
 m.installLocked(watchID, fcmToken, now)
 m.setCredentialLocked(credential)
 return m.snapshotLocked(), credential, nil
}

var ErrUnauthorized = errors.New("unauthorized")

func newCredential() (string, error) {
 raw := make([]byte, 32)
 if _, err := rand.Read(raw); err != nil { return "", fmt.Errorf("generate API credential: %w", err) }
 return hex.EncodeToString(raw), nil
}

func (m *Manager) setCredentialLocked(credential string) {
 m.credentialHash = sha256.Sum256([]byte(credential))
 m.credentialActive = true
}

// AuthenticateCredential compares only hashes and never exposes the stored hash.
func (m *Manager) AuthenticateCredential(credential string) bool {
 candidate := sha256.Sum256([]byte(credential))
 m.mu.RLock()
 defer m.mu.RUnlock()
 return m.credentialActive && subtle.ConstantTimeCompare(candidate[:], m.credentialHash[:]) == 1
}

func (m *Manager) installLocked(watchID, fcmToken string, now time.Time) {
 // NetworkID is a discovery namespace, not an authentication secret.
 sum := sha256.Sum256([]byte("pi-node-agent/network-id/v1\x00" + watchID))
 m.watchID, m.fcmToken = watchID, fcmToken
 m.networkID = hex.EncodeToString(sum[:])
 m.version++
 m.updatedAt = now.UTC()
}

func (m *Manager) snapshotLocked() Snapshot {
 return Snapshot{NetworkID:m.networkID, Version:m.version, UpdatedAt:m.updatedAt, Linked:m.networkID != ""}
}
func (m *Manager) Snapshot() Snapshot { m.mu.RLock(); defer m.mu.RUnlock(); return m.snapshotLocked() }

// FCMToken is for trusted in-process callers only. Never log or publish it.
func (m *Manager) FCMToken() string { m.mu.RLock(); defer m.mu.RUnlock(); return m.fcmToken }
func (m *Manager) WatchID() string { m.mu.RLock(); defer m.mu.RUnlock(); return m.watchID }
