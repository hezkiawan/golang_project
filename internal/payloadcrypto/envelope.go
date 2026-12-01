package payloadcrypto

import (
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"errors"

	jose "github.com/go-jose/go-jose/v4"
)

// Envelope is what the browser encrypts for every request.
type Envelope struct {
	IAT  int64           `json:"iat"`            // issued at, Unix seconds
	JTI  string          `json:"jti"`            // random id, used once
	RK   string          `json:"rk"`             // response key, 32 random bytes in base64url
	Body json.RawMessage `json:"body,omitempty"` // the original JSON body	
}

// ErrBadEnvelope is the only error the middleware shows: one message for every failure.
var ErrBadEnvelope = errors.New("bad envelope")

// DecryptEnvelope opens a request JWE and returns the envelope and the response key.
func DecryptEnvelope(compact string, key *rsa.PrivateKey, kid string) (*Envelope, []byte, error) {
	// parse the jwe into go object
	// Allowlist: exactly one key algorithm and one content algorithm (RFC 8725).
	jwe, err := jose.ParseEncryptedCompact(compact,
		[]jose.KeyAlgorithm{jose.RSA_OAEP_256},
		[]jose.ContentEncryption{jose.A256GCM},
	)
	if err != nil {
		return nil, nil, ErrBadEnvelope
	}

	// check key id The kid must be ours, so an old or foreign key is refused.
	if jwe.Header.KeyID != kid {
		return nil, nil, ErrBadEnvelope
	}

	// Decrypt also checks the GCM tag: one changed byte fails here.
	plain, err := jwe.Decrypt(key)
	if err != nil {
		return nil, nil, ErrBadEnvelope
	}

	var env Envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		return nil, nil, ErrBadEnvelope
	}

	// rk needs to become bytes
	rk, err := base64.RawURLEncoding.DecodeString(env.RK)
	if err != nil || len(rk) != 32 { // an AES-256 key is exactly 32 byte
		return nil, nil, ErrBadEnvelope
	}

	return &env, rk, nil
}

// EncryptResponse locks the response body with the browser's response key.
// "dir" means the key is used directly as the AES-GCM key.
func EncryptResponse(plain []byte, rk []byte) (string, error) {
	// CREATE AN ENCRYPTER
	// DIRECT = USE RK DIRECTLY
	enc, err := jose.NewEncrypter(jose.A256GCM, jose.Recipient{Algorithm: jose.DIRECT, Key: rk}, nil)
	if err != nil {
		return "", err
	}

	// AES-GCM Encrypt -> JWE object
	jwe, err := enc.Encrypt(plain)
	if err != nil {
		return "", err
	}

	// JWE OBJECT -> compactJWEString
	return jwe.CompactSerialize()
}
