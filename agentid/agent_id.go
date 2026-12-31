package agentid

import (
	"crypto/ed25519"
	"encoding/hex"
	"errors"
)

const (
	prefix = "agent_"
	publicKeyPrefixHexLength = 16
)

// FromPublicKey reproduces the AgentID format used by the legacy Agent code:
// "agent_" followed by the first 16 lowercase hexadecimal characters of the
// Ed25519 public key.
func FromPublicKey(publicKey ed25519.PublicKey) (string, error) {
	if len(publicKey) != ed25519.PublicKeySize {
		return "", errors.New("invalid Ed25519 public key length")
	}

	encoded := hex.EncodeToString(publicKey)
	return prefix + encoded[:publicKeyPrefixHexLength], nil
}
