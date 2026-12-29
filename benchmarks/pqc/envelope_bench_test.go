package pqcbench

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/mlkem"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash"
	"strings"
	"testing"
)

// Envelope mirrors HomeFix's real internal/payloadcrypto.Envelope JSON payload.
type Envelope struct {
	IAT  int64           `json:"iat"`
	JTI  string          `json:"jti"`
	RK   string          `json:"rk"`
	Body json.RawMessage `json:"body,omitempty"`
}

var (
	hpkeInfo  = []byte("homefix-api-v1")
	sampleEnv = Envelope{
		IAT:  1766900000,
		JTI:  "550e8400-e29b-41d4-a716-446655440000",
		RK:   base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{0x42}, 32)),
		Body: json.RawMessage(`{"identifier":"alice@homefix.io","password":"purple-giraffe-correct-horse-92!"}`),
	}
	sampleKID = "7xK9mN2pQ4rS6tU8vW0yZ1aB3cD5eF7gH9iJ1kL3mN5"
)

// scheme defines a uniform interface so RSA-2048, Pure ML-KEM, and Hybrid ML-KEM
// are benchmarked under the exact same JSON + compact base64url wire framing.
type scheme struct {
	name     string
	keyGen   func() (pubBytes []byte, sealFn func(Envelope) (string, error), openFn func(string) (Envelope, error), err error)
	encBytes func(compact string) int
}

// --- 1. Classical Baseline: RSA-2048 (RSA-OAEP-SHA256 + AES-256-GCM) ---

func rsa2048Scheme() scheme {
	return scheme{
		name: "RSA-2048",
		keyGen: func() ([]byte, func(Envelope) (string, error), func(string) (Envelope, error), error) {
			priv, err := rsa.GenerateKey(rand.Reader, 2048)
			if err != nil {
				return nil, nil, nil, err
			}
			pub := &priv.PublicKey
			pubDER, err := x509.MarshalPKIXPublicKey(pub)
			if err != nil {
				return nil, nil, nil, err
			}

			// Compact wire format matching JWE 5 parts: header.encKey.iv.ct.tag
			headerB64 := base64.RawURLEncoding.EncodeToString(
				[]byte(`{"alg":"RSA-OAEP-256","enc":"A256GCM","kid":"` + sampleKID + `"}`),
			)

			sealFn := func(env Envelope) (string, error) {
				plain, err := json.Marshal(env)
				if err != nil {
					return "", err
				}
				cek := make([]byte, 32)
				if _, err := rand.Read(cek); err != nil {
					return "", err
				}
				encKey, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, cek, nil)
				if err != nil {
					return "", err
				}
				block, err := aes.NewCipher(cek)
				if err != nil {
					return "", err
				}
				gcm, err := cipher.NewGCM(block)
				if err != nil {
					return "", err
				}
				iv := make([]byte, gcm.NonceSize())
				if _, err := rand.Read(iv); err != nil {
					return "", err
				}
				sealed := gcm.Seal(nil, iv, plain, []byte(headerB64))
				tagOffset := len(sealed) - gcm.Overhead()
				ct, tag := sealed[:tagOffset], sealed[tagOffset:]

				return strings.Join([]string{
					headerB64,
					base64.RawURLEncoding.EncodeToString(encKey),
					base64.RawURLEncoding.EncodeToString(iv),
					base64.RawURLEncoding.EncodeToString(ct),
					base64.RawURLEncoding.EncodeToString(tag),
				}, "."), nil
			}

			openFn := func(compact string) (Envelope, error) {
				parts := strings.Split(compact, ".")
				if len(parts) != 5 {
					return Envelope{}, fmt.Errorf("invalid JWE parts: %d", len(parts))
				}
				encKey, err := base64.RawURLEncoding.DecodeString(parts[1])
				if err != nil {
					return Envelope{}, err
				}
				iv, err := base64.RawURLEncoding.DecodeString(parts[2])
				if err != nil {
					return Envelope{}, err
				}
				ct, err := base64.RawURLEncoding.DecodeString(parts[3])
				if err != nil {
					return Envelope{}, err
				}
				tag, err := base64.RawURLEncoding.DecodeString(parts[4])
				if err != nil {
					return Envelope{}, err
				}

				cek, err := rsa.DecryptOAEP(sha256.New(), rand.Reader, priv, encKey, nil)
				if err != nil {
					return Envelope{}, err
				}
				block, err := aes.NewCipher(cek)
				if err != nil {
					return Envelope{}, err
				}
				gcm, err := cipher.NewGCM(block)
				if err != nil {
					return Envelope{}, err
				}
				combined := append(ct, tag...)
				plain, err := gcm.Open(nil, iv, combined, []byte(parts[0]))
				if err != nil {
					return Envelope{}, err
				}
				var env Envelope
				if err := json.Unmarshal(plain, &env); err != nil {
					return Envelope{}, err
				}
				return env, nil
			}

			return pubDER, sealFn, openFn, nil
		},
		encBytes: func(compact string) int {
			parts := strings.Split(compact, ".")
			raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
			return len(raw)
		},
	}
}

// --- 2–5. Post-Quantum & Hybrid HPKE (Go 1.26 stdlib crypto/hpke) ---

func hpkeScheme(name string, kem hpke.KEM, kdf hpke.KDF) scheme {
	return scheme{
		name: name,
		keyGen: func() ([]byte, func(Envelope) (string, error), func(string) (Envelope, error), error) {
			priv, err := kem.GenerateKey()
			if err != nil {
				return nil, nil, nil, err
			}
			pub := priv.PublicKey()

			// Compact wire format matching HomeFix feat/mlkem-hpke: hpke1.kid.enc.ct
			sealFn := func(env Envelope) (string, error) {
				plain, err := json.Marshal(env)
				if err != nil {
					return "", err
				}
				enc, sender, err := hpke.NewSender(pub, kdf, hpke.AES256GCM(), hpkeInfo)
				if err != nil {
					return "", err
				}
				ct, err := sender.Seal(nil, plain)
				if err != nil {
					return "", err
				}
				return strings.Join([]string{
					"hpke1",
					sampleKID,
					base64.RawURLEncoding.EncodeToString(enc),
					base64.RawURLEncoding.EncodeToString(ct),
				}, "."), nil
			}

			openFn := func(compact string) (Envelope, error) {
				parts := strings.Split(compact, ".")
				if len(parts) != 4 || parts[0] != "hpke1" || parts[1] != sampleKID {
					return Envelope{}, fmt.Errorf("invalid HPKE envelope")
				}
				enc, err := base64.RawURLEncoding.DecodeString(parts[2])
				if err != nil {
					return Envelope{}, err
				}
				ct, err := base64.RawURLEncoding.DecodeString(parts[3])
				if err != nil {
					return Envelope{}, err
				}
				recipient, err := hpke.NewRecipient(enc, priv, kdf, hpke.AES256GCM(), hpkeInfo)
				if err != nil {
					return Envelope{}, err
				}
				plain, err := recipient.Open(nil, ct)
				if err != nil {
					return Envelope{}, err
				}
				var env Envelope
				if err := json.Unmarshal(plain, &env); err != nil {
					return Envelope{}, err
				}
				return env, nil
			}

			return pub.Bytes(), sealFn, openFn, nil
		},
		encBytes: func(compact string) int {
			parts := strings.Split(compact, ".")
			raw, _ := base64.RawURLEncoding.DecodeString(parts[2])
			return len(raw)
		},
	}
}

func allSchemes() []scheme {
	return []scheme{
		rsa2048Scheme(),
		hpkeScheme("Pure_MLKEM768", hpke.MLKEM768(), hpke.HKDFSHA256()),
		hpkeScheme("Hybrid_MLKEM768_X25519", hpke.MLKEM768X25519(), hpke.HKDFSHA256()),
		hpkeScheme("Pure_MLKEM1024", hpke.MLKEM1024(), hpke.HKDFSHA384()),
		hpkeScheme("Hybrid_MLKEM1024_P384", hpke.MLKEM1024P384(), hpke.HKDFSHA384()),
	}
}

// TestWireSizesAndCorrectness verifies round-trip correctness and prints exact byte sizes
// for all 5 algorithms using the identical HomeFix JSON envelope.
func TestWireSizesAndCorrectness(t *testing.T) {
	rawJSON, _ := json.Marshal(sampleEnv)
	t.Logf("Plaintext Envelope JSON size: %d bytes\n", len(rawJSON))
	t.Logf("%-24s | %8s | %8s | %14s", "Algorithm", "PubKey B", "EncKey B", "Compact Wire B")
	t.Logf("%s", strings.Repeat("-", 64))

	for _, sc := range allSchemes() {
		pubBytes, sealFn, openFn, err := sc.keyGen()
		if err != nil {
			t.Fatalf("%s keyGen failed: %v", sc.name, err)
		}
		compact, err := sealFn(sampleEnv)
		if err != nil {
			t.Fatalf("%s seal failed: %v", sc.name, err)
		}
		got, err := openFn(compact)
		if err != nil {
			t.Fatalf("%s open failed: %v", sc.name, err)
		}
		if got.JTI != sampleEnv.JTI || !bytes.Equal(got.Body, sampleEnv.Body) {
			t.Fatalf("%s round-trip mismatch: got %+v", sc.name, got)
		}
		t.Logf("%-24s | %8d | %8d | %14d", sc.name, len(pubBytes), sc.encBytes(compact), len(compact))
	}
}

// =============================================================================
// PART 1: Pure KEM Only (Encapsulate / Decapsulate — NO AES-GCM, NO JSON, NO base64)
// =============================================================================

type kemOnlyScheme struct {
	name  string
	setup func() (
		encapsulate func() (sharedSecret, enc []byte, err error),
		decapsulate func(enc []byte) (sharedSecret []byte, err error),
		err error,
	)
}

func allKEMOnlySchemes() []kemOnlyScheme {
	return []kemOnlyScheme{
		// 1. Classical RSA-2048 OAEP key transport (32-byte random secret)
		{
			name: "RSA-2048",
			setup: func() (func() ([]byte, []byte, error), func([]byte) ([]byte, error), error) {
				priv, err := rsa.GenerateKey(rand.Reader, 2048)
				if err != nil {
					return nil, nil, err
				}
				pub := &priv.PublicKey
				encFn := func() ([]byte, []byte, error) {
					ss := make([]byte, 32)
					if _, err := rand.Read(ss); err != nil {
						return nil, nil, err
					}
					ct, err := rsa.EncryptOAEP(sha256.New(), rand.Reader, pub, ss, nil)
					return ss, ct, err
				}
				decFn := func(ct []byte) ([]byte, error) {
					return rsa.DecryptOAEP(sha256.New(), rand.Reader, priv, ct, nil)
				}
				return encFn, decFn, nil
			},
		},

		// 2. Direct Go stdlib crypto/mlkem ML-KEM-768 (zero HPKE, zero ECDH, zero AES)
		{
			name: "Pure_MLKEM768",
			setup: func() (func() ([]byte, []byte, error), func([]byte) ([]byte, error), error) {
				dk, err := mlkem.GenerateKey768()
				if err != nil {
					return nil, nil, err
				}
				ek := dk.EncapsulationKey()
				encFn := func() ([]byte, []byte, error) {
					ss, ct := ek.Encapsulate()
					return ss, ct, nil
				}
				decFn := func(ct []byte) ([]byte, error) {
					return dk.Decapsulate(ct)
				}
				return encFn, decFn, nil
			},
		},

		// 3. Hybrid ML-KEM-768 + X25519 (pure KEM + SHA-256 combiner, zero AES)
		hybridKEMOnly("Hybrid_MLKEM768_X25519", ecdh.X25519(), sha256.New, false),

		// 4. Direct Go stdlib crypto/mlkem ML-KEM-1024 (zero HPKE, zero ECDH, zero AES)
		{
			name: "Pure_MLKEM1024",
			setup: func() (func() ([]byte, []byte, error), func([]byte) ([]byte, error), error) {
				dk, err := mlkem.GenerateKey1024()
				if err != nil {
					return nil, nil, err
				}
				ek := dk.EncapsulationKey()
				encFn := func() ([]byte, []byte, error) {
					ss, ct := ek.Encapsulate()
					return ss, ct, nil
				}
				decFn := func(ct []byte) ([]byte, error) {
					return dk.Decapsulate(ct)
				}
				return encFn, decFn, nil
			},
		},

		// 5. Hybrid ML-KEM-1024 + P-384 (pure KEM + SHA-384 combiner, zero AES)
		hybridKEMOnly("Hybrid_MLKEM1024_P384", ecdh.P384(), sha512.New384, true),
	}
}

func hybridKEMOnly(name string, curve ecdh.Curve, newHash func() hash.Hash, use1024 bool) kemOnlyScheme {
	return kemOnlyScheme{
		name: name,
		setup: func() (func() ([]byte, []byte, error), func([]byte) ([]byte, error), error) {
			ecdhPriv, err := curve.GenerateKey(rand.Reader)
			if err != nil {
				return nil, nil, err
			}
			ecdhPub := ecdhPriv.PublicKey()

			var (
				pqCTLen int
				pqEnc   func() (ss, ct []byte)
				pqDec   func(ct []byte) ([]byte, error)
			)
			if use1024 {
				dk, err := mlkem.GenerateKey1024()
				if err != nil {
					return nil, nil, err
				}
				ek := dk.EncapsulationKey()
				pqCTLen = mlkem.CiphertextSize1024
				pqEnc = ek.Encapsulate
				pqDec = dk.Decapsulate
			} else {
				dk, err := mlkem.GenerateKey768()
				if err != nil {
					return nil, nil, err
				}
				ek := dk.EncapsulationKey()
				pqCTLen = mlkem.CiphertextSize768
				pqEnc = ek.Encapsulate
				pqDec = dk.Decapsulate
			}

			combine := func(pqSS, ecdhSS, ephPub, rxPub []byte) []byte {
				h := newHash()
				h.Write(pqSS)
				h.Write(ecdhSS)
				h.Write(ephPub)
				h.Write(rxPub)
				return h.Sum(nil)
			}

			rxPubBytes := ecdhPub.Bytes()

			encFn := func() ([]byte, []byte, error) {
				pqSS, pqCT := pqEnc()
				ephPriv, err := curve.GenerateKey(rand.Reader)
				if err != nil {
					return nil, nil, err
				}
				ecdhSS, err := ephPriv.ECDH(ecdhPub)
				if err != nil {
					return nil, nil, err
				}
				ephPubBytes := ephPriv.PublicKey().Bytes()
				ss := combine(pqSS, ecdhSS, ephPubBytes, rxPubBytes)

				enc := make([]byte, 0, len(pqCT)+len(ephPubBytes))
				enc = append(enc, pqCT...)
				enc = append(enc, ephPubBytes...)
				return ss, enc, nil
			}

			decFn := func(enc []byte) ([]byte, error) {
				if len(enc) <= pqCTLen {
					return nil, fmt.Errorf("invalid hybrid enc length: %d", len(enc))
				}
				pqSS, err := pqDec(enc[:pqCTLen])
				if err != nil {
					return nil, err
				}
				ephPubBytes := enc[pqCTLen:]
				ephPub, err := curve.NewPublicKey(ephPubBytes)
				if err != nil {
					return nil, err
				}
				ecdhSS, err := ecdhPriv.ECDH(ephPub)
				if err != nil {
					return nil, err
				}
				return combine(pqSS, ecdhSS, ephPubBytes, rxPubBytes), nil
			}

			return encFn, decFn, nil
		},
	}
}

// TestKEMOnlyCorrectness verifies shared secrets match for all 5 pure KEM schemes.
func TestKEMOnlyCorrectness(t *testing.T) {
	for _, sc := range allKEMOnlySchemes() {
		encFn, decFn, err := sc.setup()
		if err != nil {
			t.Fatalf("%s setup failed: %v", sc.name, err)
		}
		senderSS, enc, err := encFn()
		if err != nil {
			t.Fatalf("%s encapsulate failed: %v", sc.name, err)
		}
		receiverSS, err := decFn(enc)
		if err != nil {
			t.Fatalf("%s decapsulate failed: %v", sc.name, err)
		}
		if !bytes.Equal(senderSS, receiverSS) {
			t.Fatalf("%s shared secret mismatch", sc.name)
		}
	}
}

// BenchmarkKEMOnly measures pure key establishment (Encapsulate & Decapsulate)
// with zero AES-256-GCM, zero HPKE framing, zero JSON, and zero base64url.
func BenchmarkKEMOnly(b *testing.B) {
	for _, sc := range allKEMOnlySchemes() {
		b.Run(sc.name, func(b *testing.B) {
			encFn, decFn, err := sc.setup()
			if err != nil {
				b.Fatal(err)
			}
			_, sampleEnc, err := encFn()
			if err != nil {
				b.Fatal(err)
			}

			b.Run("Encapsulate", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, _, err := encFn(); err != nil {
						b.Fatal(err)
					}
				}
			})

			b.Run("Decapsulate", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := decFn(sampleEnc); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}

// =============================================================================
// PART 2: Full Payload Encryption (KEM + HKDF + AES-256-GCM + JSON + base64url)
// =============================================================================

// BenchmarkPayloadEncryption runs apples-to-apples KeyGen, Seal (client encrypt),
// and Open (server decrypt) benchmarks across all 5 schemes.
func BenchmarkPayloadEncryption(b *testing.B) {
	for _, sc := range allSchemes() {
		b.Run(sc.name, func(b *testing.B) {
			// 1. KeyGen (one-time / rotation cost)
			b.Run("KeyGen", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, _, _, err := sc.keyGen(); err != nil {
						b.Fatal(err)
					}
				}
			})

			// Pre-generate key & sample sealed envelope outside timed loops
			_, sealFn, openFn, err := sc.keyGen()
			if err != nil {
				b.Fatal(err)
			}
			sampleCompact, err := sealFn(sampleEnv)
			if err != nil {
				b.Fatal(err)
			}

			// 2. Seal (client encrypt + base64url compact wire framing)
			b.Run("Seal", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := sealFn(sampleEnv); err != nil {
						b.Fatal(err)
					}
				}
			})

			// 3. Open (server decrypt + base64url decode + JSON unmarshal)
			b.Run("Open", func(b *testing.B) {
				b.ReportAllocs()
				for i := 0; i < b.N; i++ {
					if _, err := openFn(sampleCompact); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
