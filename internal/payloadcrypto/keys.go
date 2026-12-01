package payloadcrypto

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"errors"
	"os"

	"github.com/go-jose/go-jose/v4"
)

func LoadPrivateKey(path string) (*rsa.PrivateKey, string, error) {
	// read the pem file
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, "", err
	}

	// pem.Decode finds the BEGIN/END block and base64-decodes it
	// now block.Bytes contains the DER bytes
	block, _ := pem.Decode(data)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, "", errors.New("no PRIVATE KEY block in " + path)
	}

	// parse PKCS#8 to GO format
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, "", err
	}

	// type assertion, PKCS#8 can hold other key types too, so check it is RSA
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, "", errors.New("the key in " + path + " is not an RSA key")
	}

	// generate keyid
	// private key contains public key so &key.publicKey works
	publicJWK := jose.JSONWebKey{Key: &key.PublicKey}
	// hash they kay ->  SHA256(public key) -> used to make kid (RFC 7638)
	thumbprint, err := publicJWK.Thumbprint(crypto.SHA256)
	if err != nil {
		return nil, "", err
	}
	// conversts binary hash SHA256 to BASE64 url-safe kid
	kid := base64.RawURLEncoding.EncodeToString(thumbprint)

	return key, kid, nil
}

// Private key -> extract public key -> build the JWKS
// PublicJWKS returns only the PUBLIC half, ready to send as JSON.
func PublicJWKS(key *rsa.PrivateKey, kid string) jose.JSONWebKeySet {
	return jose.JSONWebKeySet{
		Keys: []jose.JSONWebKey{{
			Key:       &key.PublicKey, // extract public key -> &key.PublicKey
			KeyID:     kid,
			Algorithm: string(jose.RSA_OAEP_256), // tells the browser which algorithm to use
			Use:       "enc",                     // this key is for encryption, not signatures
		}},
	}
}
