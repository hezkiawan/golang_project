package payloadcrypto

import (
	"crypto/hpke"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	jose "github.com/go-jose/go-jose/v4"
)

// Envelope is what the browser encrypts for every request (unchanged from RSA version!).
type Envelope struct {
	IAT  int64           `json:"iat"`            // issued at, Unix seconds
	JTI  string          `json:"jti"`            // random id, used once
	RK   string          `json:"rk"`             // response key, 32 random bytes in base64url
	Body json.RawMessage `json:"body,omitempty"` // the original JSON body
}

// ErrBadEnvelope is the only error the middleware shows: one message for every failure.
var ErrBadEnvelope = errors.New("bad envelope")

// EncryptEnvelope seals an Envelope using Hybrid Post-Quantum HPKE (MLKEM1024-P384 + HKDF-SHA384 + AES-256-GCM).
// Produces a 4-part compact string: hpke1.<kid>.<base64url(enc)>.<base64url(ciphertext)>
func EncryptEnvelope(env Envelope, pubKey hpke.PublicKey, kid string) (string, error) {
	// Step 1: Serialize the Envelope struct to plain JSON bytes.
	plain, err := json.Marshal(env)
	if err != nil {
		return "", err
	}

	// Step 2: Run HPKE Sender setup (ML-KEM-1024 + P-384 Encapsulation + HKDF-SHA384).
	// Produces:
	//   - enc: 1,665-byte encapsulated key sent to the server (1,568B ML-KEM-1024 + 97B P-384)
	//   - sender: AEAD context holding the derived AES-256-GCM key & nonce (never sent!)
	enc, sender, err := hpke.NewSender(pubKey, hpke.HKDFSHA384(), hpke.AES256GCM(), []byte(HPKEInfo))
	if err != nil {
		return "", err
	}

	// Step 3: Encrypt the JSON envelope with AES-256-GCM (appends 16-byte authentication tag).
	ct, err := sender.Seal(nil, plain)
	if err != nil {
		return "", err
	}

	// Step 4: Pack into a compact dot-separated 4-part string (safe in both POST body and GET header).
	return strings.Join([]string{
		HPKEVersion,
		kid,
		base64.RawURLEncoding.EncodeToString(enc),
		base64.RawURLEncoding.EncodeToString(ct),
	}, "."), nil
}

// DecryptEnvelope opens a compact 4-part HPKE request envelope and returns the Envelope + response key (rk).
func DecryptEnvelope(compact string, key hpke.PrivateKey, kid string) (*Envelope, []byte, error) {
	// Step 1: Split compact envelope into its exact 4 parts: version . kid . enc . ciphertext.
	parts := strings.Split(compact, ".")
	if len(parts) != 4 {
		return nil, nil, ErrBadEnvelope
	}
	version, headerKID, encB64, ctB64 := parts[0], parts[1], parts[2], parts[3]

	// Step 2: Strict algorithm/version allowlist (only "hpke1" = MLKEM1024-P384 + HKDF-SHA384 + A256GCM).
	if version != HPKEVersion {
		return nil, nil, ErrBadEnvelope
	}

	// Step 3: Verify key ID matches our active key (refuses rotated/old or foreign keys).
	if headerKID != kid {
		return nil, nil, ErrBadEnvelope
	}

	// Step 4: Base64url-decode the encapsulated key (enc) and AES-256-GCM ciphertext (ct).
	enc, err := base64.RawURLEncoding.DecodeString(encB64)
	if err != nil || len(enc) == 0 {
		return nil, nil, ErrBadEnvelope
	}
	ct, err := base64.RawURLEncoding.DecodeString(ctB64)
	if err != nil || len(ct) == 0 {
		return nil, nil, ErrBadEnvelope
	}

	// Step 5: Run HPKE Recipient setup (ML-KEM-1024 + P-384 Decapsulation + HKDF-SHA384).
	// Recovers the exact same AES-256-GCM key & nonce the browser derived!
	recipient, err := hpke.NewRecipient(enc, key, hpke.HKDFSHA384(), hpke.AES256GCM(), []byte(HPKEInfo))
	if err != nil {
		return nil, nil, ErrBadEnvelope
	}

	// Step 6: Decrypt and verify the AES-256-GCM authentication tag (even 1 tampered bit fails here!).
	plain, err := recipient.Open(nil, ct)
	if err != nil {
		return nil, nil, ErrBadEnvelope
	}

	// Step 7: Unmarshal the decrypted Envelope JSON and decode the 32-byte response key (rk).
	var env Envelope
	if err := json.Unmarshal(plain, &env); err != nil {
		return nil, nil, ErrBadEnvelope
	}
	rk, err := base64.RawURLEncoding.DecodeString(env.RK)
	if err != nil || len(rk) != 32 { // AES-256 requires exactly 32 bytes
		return nil, nil, ErrBadEnvelope
	}

	return &env, rk, nil
}

// EncryptResponse locks the response body with the browser's ephemeral response key (rk).
// UNCHANGED from the RSA version! AES-256-GCM (256-bit symmetric key) is already quantum-safe
// (Grover's algorithm only halves security to 128 bits), and rk was delivered inside our PQ HPKE request.
func EncryptResponse(plain []byte, rk []byte) (string, error) {
	// Step 1: Create a direct JWE encrypter using rk directly as the AES-256-GCM key ("dir" + A256GCM).
	enc, err := jose.NewEncrypter(jose.A256GCM, jose.Recipient{Algorithm: jose.DIRECT, Key: rk}, nil)
	if err != nil {
		return "", err
	}

	// Step 2: Encrypt response JSON bytes with AES-256-GCM.
	jwe, err := enc.Encrypt(plain)
	if err != nil {
		return "", err
	}

	// Step 3: Serialize into a compact JWE string for the browser to decrypt with rk.
	return jwe.CompactSerialize()
}
