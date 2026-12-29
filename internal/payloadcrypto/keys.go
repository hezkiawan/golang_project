package payloadcrypto

import (
	"crypto/hpke"
	"crypto/sha256"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"os"
)

const (
	// HPKEVersion is the compact envelope prefix (pinned to our exact HPKE cipher suite).
	HPKEVersion = "hpke1"

	// HPKEAlgorithm is published in GET /auth/jwks so the browser verifies which suite to run.
	HPKEAlgorithm = "HPKE-MLKEM1024-P384-HKDF-SHA384-A256GCM"

	// HPKEInfo binds all derived keys to HomeFix's API domain (prevents cross-protocol reuse).
	HPKEInfo = "homefix-api-v1"

	hpkePrivateKeyPEMType = "HPKE MLKEM1024-P384 PRIVATE KEY"
)

// PublicKeyEntry represents one public key returned by GET /auth/jwks.
type PublicKeyEntry struct {
	KID string `json:"kid"` // SHA-256 thumbprint of the raw public key bytes
	KTY string `json:"kty"` // "HPKE"
	Alg string `json:"alg"` // "HPKE-MLKEM1024-P384-HKDF-SHA384-A256GCM"
	Use string `json:"use"` // "enc" (encryption only)
	Pub string `json:"pub"` // base64url-encoded RFC 9180 MLKEM1024-P384 public key (1,665 bytes)
}

// PublicKeySet mirrors the JWKS { "keys": [...] } shape so key rotation and discovery stay identical.
type PublicKeySet struct {
	Keys []PublicKeyEntry `json:"keys"`
}

// LoadPrivateKey reads the PEM-encoded MLKEM1024-P384 private key from disk and computes its kid.
func LoadPrivateKey(path string) (hpke.PrivateKey, string, error) {
	// Step 1: Read the PEM file from disk (e.g. keys/hpke_private.pem).
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}

	// Step 2: Decode the PEM block and confirm it is our HPKE MLKEM1024-P384 key (not an old RSA key).
	block, _ := pem.Decode(data)
	if block == nil || block.Type != hpkePrivateKeyPEMType {
		return nil, "", errors.New("no " + hpkePrivateKeyPEMType + " block in " + path + " (run: go run ./cmd/genkey and set ENC_PRIVATE_KEY_PATH=keys/hpke_private.pem)")
	}

	// Step 3: Deserialize raw bytes into Go 1.26's native MLKEM1024-P384 PrivateKey.
	key, err := hpke.MLKEM1024P384().NewPrivateKey(block.Bytes)
	if err != nil {
		return nil, "", err
	}

	// Step 4: Derive a deterministic key ID (kid) = base64url(SHA-256(publicKeyBytes)).
	pubBytes := key.PublicKey().Bytes()
	thumbprint := sha256.Sum256(pubBytes)
	kid := base64.RawURLEncoding.EncodeToString(thumbprint[:])

	return key, kid, nil
}

// PublicJWKS extracts ONLY the public half of the MLKEM1024-P384 key, ready to serve at GET /auth/jwks.
func PublicJWKS(key hpke.PrivateKey, kid string) PublicKeySet {
	pubBytes := key.PublicKey().Bytes()
	return PublicKeySet{
		Keys: []PublicKeyEntry{{
			KID: kid,
			KTY: "HPKE",
			Alg: HPKEAlgorithm,
			Use: "enc",
			Pub: base64.RawURLEncoding.EncodeToString(pubBytes),
		}},
	}
}
