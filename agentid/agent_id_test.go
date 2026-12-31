package agentid

import (
	"crypto/ed25519"
	"encoding/hex"
	"testing"
)

func TestFromPublicKeyMatchesLegacyFormat(t *testing.T) {
	publicKey := make(ed25519.PublicKey, ed25519.PublicKeySize)
	for i := range publicKey {
		publicKey[i] = byte(i)
	}

	got, err := FromPublicKey(publicKey)
	if err != nil {
		t.Fatal(err)
	}

	want := "agent_" + hex.EncodeToString(publicKey)[:16]
	if got != want {
		t.Fatalf("FromPublicKey() = %q, want %q", got, want)
	}
}

func TestFromPublicKeyRejectsWrongLength(t *testing.T) {
	if _, err := FromPublicKey(ed25519.PublicKey{1, 2, 3}); err == nil {
		t.Fatal("expected invalid key length error")
	}
}
