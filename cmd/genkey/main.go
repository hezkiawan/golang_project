package main

import (
	"crypto/rand" //OS secure random generator instead of GO's
	"crypto/rsa"  // this generates the RSA private key
	"crypto/x509" //convert go key object to standard format
	"encoding/pem" // turns key from binary to text format
	"log"
	"os"
)

// genkey creates the RSA key pair for payload encryption
// this only run once
func main() {
	path := "keys/enc_private.pem"

	// check if file / key already exist,
	// prevent mismatch between server private key and client public key
	if _, err := os.Stat(path); err == nil {
		log.Fatal(path, "already exists. Delete to generate a new key pair")
	}

	// 2048-bit RSA modulus size:  the size Meta and Mastercard use for payload encryption.
	// generate the key pair
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		log.Fatal(err)
	}

	// DER: Distinguished Encoding Rules, converting the key from go format to binary / PKCS8
	// PKCS#8 is the standard container format for a private key.
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		log.Fatal(err)
	}

	// create folder in dir / disk named keys/
	// 0o700 -> linux permission -> only owner can read, write execute
	if err := os.MkdirAll("keys", 0o700); err != nil {
		log.Fatal(err)
	}

	// PEM : wraps binary as base64 file
	block := &pem.Block{Type: "PRIVATE KEY", Bytes: der}
	// EncodeToMemory = DER -> PEM text file
	// it will result in private key in file, because we can just derive the public key from that
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		log.Fatal(err)
	}

}
