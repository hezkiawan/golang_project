package payloadcrypto

import (
	"crypto/hpke"
	"encoding/base64"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadPrivateKeyAndPublicJWKS(t *testing.T) {
	// Step 1: Generate a fresh MLKEM1024-P384 key pair and save it as PEM in a temp dir.
	priv, err := hpke.MLKEM1024P384().GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := priv.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(t.TempDir(), "hpke_private.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  hpkePrivateKeyPEMType,
		Bytes: raw,
	})
	if err := os.WriteFile(keyPath, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	// Step 2: Reload via LoadPrivateKey and verify kid + PublicJWKS shape.
	loaded, kid, err := LoadPrivateKey(keyPath)
	if err != nil {
		t.Fatalf("LoadPrivateKey failed: %v", err)
	}
	if kid == "" {
		t.Fatal("expected non-empty kid")
	}

	jwks := PublicJWKS(loaded, kid)
	if len(jwks.Keys) != 1 {
		t.Fatalf("expected 1 key, got %d", len(jwks.Keys))
	}
	entry := jwks.Keys[0]
	if entry.KID != kid || entry.KTY != "HPKE" || entry.Alg != HPKEAlgorithm || entry.Use != "enc" {
		t.Fatalf("unexpected JWKS entry: %+v", entry)
	}

	// Step 3: Verify the published base64url public key deserializes cleanly and matches MLKEM1024-P384 size (1,665 bytes).
	pubBytes, err := base64.RawURLEncoding.DecodeString(entry.Pub)
	if err != nil {
		t.Fatalf("decode pub: %v", err)
	}
	if len(pubBytes) != 1665 {
		t.Fatalf("expected 1665-byte MLKEM1024-P384 public key, got %d bytes", len(pubBytes))
	}
	pubKey, err := hpke.MLKEM1024P384().NewPublicKey(pubBytes)
	if err != nil {
		t.Fatalf("NewPublicKey failed: %v", err)
	}

	// Step 4: Verify round-trip encryption & decryption using the published public key -> loaded private key.
	rk := make([]byte, 32)
	for i := range rk {
		rk[i] = byte(i + 1)
	}
	env := Envelope{
		IAT:  1700000000,
		JTI:  "test-jti",
		RK:   base64.RawURLEncoding.EncodeToString(rk),
		Body: []byte(`{"hello":"post-quantum"}`),
	}
	compact, err := EncryptEnvelope(env, pubKey, kid)
	if err != nil {
		t.Fatalf("EncryptEnvelope failed: %v", err)
	}
	parts := strings.Split(compact, ".")
	if len(parts) != 4 || parts[0] != HPKEVersion || parts[1] != kid {
		t.Fatalf("unexpected compact envelope header: %v", parts[:2])
	}

	gotEnv, gotRK, err := DecryptEnvelope(compact, loaded, kid)
	if err != nil {
		t.Fatalf("DecryptEnvelope failed: %v", err)
	}
	if string(gotEnv.Body) != `{"hello":"post-quantum"}` || len(gotRK) != 32 {
		t.Fatalf("unexpected decrypted payload: env=%+v rkLen=%d", gotEnv, len(gotRK))
	}
}

func TestLoadPrivateKeyRejectsLegacyRSAPEM(t *testing.T) {
	keyPath := filepath.Join(t.TempDir(), "enc_private.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: []byte("not-an-hpke-key"),
	})
	if err := os.WriteFile(keyPath, pemBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := LoadPrivateKey(keyPath); err == nil {
		t.Fatal("expected LoadPrivateKey to reject legacy RSA PEM block")
	}
}
