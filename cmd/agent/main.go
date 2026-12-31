package main

import (
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

const (
	dmiDir = "/sys/class/dmi/id"
	keyInfo = "pi-node-agent/hardware-identity/v1"
)

type hardwareIdentity struct {
	Source string `json:"source"`
	Fingerprint string `json:"hardware_fingerprint"`
	PublicKey string `json:"public_key_ed25519"`
	AgentID string `json:"agent_id"`
	KeyStorage string `json:"private_key_storage"`
}

func readFirst(paths ...string) string {
	for _, p := range paths {
		b, err := os.ReadFile(filepath.Clean(p))
		if err != nil {
			continue
		}
		v := strings.TrimSpace(string(b))
		if v != "" && !strings.EqualFold(v, "none") && !strings.EqualFold(v, "default string") && v != "00000000-0000-0000-0000-000000000000" {
			return strings.ToLower(v)
		}
	}
	return ""
}

// Collects identifiers commonly exposed by Linux DMI across OEM vendors.
// It deliberately refuses CPU-only or MAC-only identity: those values are
// not unique or stable enough to safely identify a physical machine.
func collectHardwareMaterial() ([]byte, string, error) {
	fields := []struct{ name, value string }{
		{"product_uuid", readFirst(dmiDir + "/product_uuid")},
		{"product_serial", readFirst(dmiDir + "/product_serial")},
		{"board_serial", readFirst(dmiDir + "/board_serial")},
		{"chassis_serial", readFirst(dmiDir + "/chassis_serial")},
	}
	var parts []string
	for _, f := range fields {
		if f.value != "" {
			parts = append(parts, f.name+"="+f.value)
		}
	}
	if len(parts) == 0 {
		return nil, "", errors.New("no stable DMI hardware identifier is visible; refusing to generate a weak or machine-cloned identity")
	}
	material := strings.Join(parts, "\n")
	sum := sha256.Sum256([]byte(material))
	return sum[:], "linux-dmi:" + strings.Join(fieldNames(parts), "+"), nil
}

func fieldNames(parts []string) []string {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if i := strings.IndexByte(p, '='); i >= 0 {
			out = append(out, p[:i])
		}
	}
	return out
}

// HMAC-SHA256 expansion creates a deterministic Ed25519 seed.
// NOTE: DMI serials/UUIDs are identifiers, not cryptographic secrets.
// This makes the key reproducible, not resistant to cloning or extraction.
func deriveSeed(material []byte) []byte {
	extract := hmac.New(sha256.New, []byte(keyInfo))
	_, _ = extract.Write(material)
	prk := extract.Sum(nil)

	expand := hmac.New(sha256.New, prk)
	_, _ = expand.Write([]byte("ed25519-seed-v1"))
	_, _ = expand.Write([]byte{1})
	return expand.Sum(nil)[:ed25519.SeedSize]
}

func buildIdentity() (hardwareIdentity, ed25519.PrivateKey, error) {
	material, source, err := collectHardwareMaterial()
	if err != nil {
		return hardwareIdentity{}, nil, err
	}
	seed := deriveSeed(material)
	defer zero(seed)

	privateKey := ed25519.NewKeyFromSeed(seed)
	publicKey := privateKey.Public().(ed25519.PublicKey)

	fp := sha256.Sum256(material)
	pub := hex.EncodeToString(publicKey)
	return hardwareIdentity{
		Source: source,
		Fingerprint: hex.EncodeToString(fp[:]),
		PublicKey: pub,
		AgentID: "agent_" + hex.EncodeToString(fp[:8]),
		KeyStorage: "ephemeral RAM only; never written to disk",
	}, privateKey, nil
}

func zero(b []byte) {
	for i := range b {
		b[i] = 0
	}
}

func main() {
	id, signingKey, err := buildIdentity()
	if err != nil {
		log.Fatal(err)
	}
	port := strings.TrimSpace(os.Getenv("PORT"))
	if port == "" {
		port = "8080"
	}

	defer zero(signingKey)

	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})
	http.HandleFunc("/identity", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(id)
	})

	http.HandleFunc("/sign", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		challenge, err := io.ReadAll(io.LimitReader(r.Body, 4097))
		if err != nil || len(challenge) == 0 || len(challenge) > 4096 {
			http.Error(w, "challenge must contain 1..4096 bytes", http.StatusBadRequest)
			return
		}
		signature := ed25519.Sign(signingKey, challenge)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"public_key_ed25519": id.PublicKey,
			"signature_ed25519": hex.EncodeToString(signature),
		})
	})

	addr := ":" + port
	fmt.Printf("Pi Node Agent identity service listening on %s\n", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
