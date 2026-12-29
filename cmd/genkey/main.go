package main

import (
	"crypto/hpke"  // Go 1.26 stdlib RFC 9180 HPKE (includes MLKEM1024-P384!)
	"encoding/pem" // wraps raw binary key bytes into PEM text format
	"log"
	"os"
)

// genkey creates a post-quantum hybrid MLKEM1024-P384 private key for API payload encryption.
// Keeps the old RSA key (keys/enc_private.pem) untouched
func main() {
	path := "keys/hpke_private.pem"

	// Step 1: Refuse to overwrite an existing key file (prevents breaking live clients by accident).
	if _, err := os.Stat(path); err == nil {
		log.Fatal(path, " already exists. Delete it first to generate a new key pair.")
	}

	// Step 2: Generate a Hybrid Post-Quantum key pair:
	//   - ML-KEM-1024 (NIST FIPS 203 Level 5, quantum-resistant)
	//   - P-384 (384-bit classical elliptic curve, aligned with Dec 2026 BSI advisory)
	privKey, err := hpke.MLKEM1024P384().GenerateKey()
	if err != nil {
		log.Fatal("generate MLKEM1024-P384 key: ", err)
	}

	// Step 3: Serialize the private key using RFC 9180 SerializePrivateKey format.
	rawBytes, err := privKey.Bytes()
	if err != nil {
		log.Fatal("serialize private key: ", err)
	}

	// Step 4: Ensure keys/ directory exists (owner-only permissions).
	if err := os.MkdirAll("keys", 0o700); err != nil {
		log.Fatal(err)
	}

	// Step 5: Wrap raw bytes in a labeled PEM block and save to disk (owner read/write only).
	block := &pem.Block{
		Type:  "HPKE MLKEM1024-P384 PRIVATE KEY",
		Bytes: rawBytes,
	}
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		log.Fatal(err)
	}

	log.Printf("generated %s (private=%d bytes, public=%d bytes)", path, len(rawBytes), len(privKey.PublicKey().Bytes()))
}
