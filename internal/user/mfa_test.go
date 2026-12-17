package user

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

func testAESKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}
	return key
}

func TestEncryptDecryptMFASecret(t *testing.T) {
	key := testAESKey(t)
	secret := "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

	c1, err := EncryptMFASecret(key, secret)
	if err != nil {
		t.Fatalf("EncryptMFASecret #1 failed: %v", err)
	}
	c2, err := EncryptMFASecret(key, secret)
	if err != nil {
		t.Fatalf("EncryptMFASecret #2 failed: %v", err)
	}
	if c1 == c2 {
		t.Fatal("encrypting the same secret twice must use a fresh random nonce")
	}

	got, err := DecryptMFASecret(key, c1)
	if err != nil {
		t.Fatalf("DecryptMFASecret failed: %v", err)
	}
	if got != secret {
		t.Fatalf("decrypted secret mismatch: got %q, want %q", got, secret)
	}

	// Tampering with 1 byte of ciphertext must fail GCM authentication
	raw, _ := base64.StdEncoding.DecodeString(c1)
	raw[len(raw)-1] ^= 0xFF
	tampered := base64.StdEncoding.EncodeToString(raw)
	if _, err := DecryptMFASecret(key, tampered); err == nil {
		t.Fatal("expected error when decrypting tampered ciphertext")
	}

	// Wrong key must fail decryption
	wrongKey := testAESKey(t)
	if _, err := DecryptMFASecret(wrongKey, c1); err == nil {
		t.Fatal("expected error when decrypting with wrong key")
	}
}

func TestMFAChallengeIsolation(t *testing.T) {
	jwtSecret := []byte("super-secret-jwt-key-for-test")

	tokenStr, err := SignMFAChallenge(jwtSecret, 42, mfaPurposeVerify)
	if err != nil {
		t.Fatalf("SignMFAChallenge failed: %v", err)
	}

	// Valid purpose succeeds
	uid, err := VerifyMFAChallenge(jwtSecret, tokenStr, mfaPurposeVerify)
	if err != nil || uid != 42 {
		t.Fatalf("VerifyMFAChallenge got (uid=%d, err=%v), want (42, nil)", uid, err)
	}

	// Wrong purpose (setup vs verify) is rejected
	if _, err := VerifyMFAChallenge(jwtSecret, tokenStr, mfaPurposeSetup); err == nil {
		t.Fatal("expected error when verifying mfa_verify token as mfa_setup")
	}

	// Critical: raw JWT_SECRET (used by AuthMiddleware) MUST reject the MFA challenge token
	parsed, err := jwt.Parse(tokenStr, func(tok *jwt.Token) (any, error) {
		return jwtSecret, nil
	})
	if err == nil && parsed.Valid {
		t.Fatal("MFA challenge token must NEVER validate against raw JWT_SECRET")
	}
}

func TestVerifyTOTPCodeStrict_ZeroSkew(t *testing.T) {
	secret, qrDataURL, err := GenerateTOTPSetup("alice@example.com")
	if err != nil {
		t.Fatalf("GenerateTOTPSetup failed: %v", err)
	}
	if secret == "" {
		t.Fatal("expected non-empty TOTP secret")
	}
	if !strings.HasPrefix(qrDataURL, "data:image/png;base64,") {
		t.Fatalf("expected PNG data URL, got prefix %q", qrDataURL[:min(30, len(qrDataURL))])
	}

	genCode := func(at time.Time) string {
		code, err := totp.GenerateCodeCustom(secret, at, totp.ValidateOpts{
			Period:    mfaPeriodSeconds,
			Skew:      0,
			Digits:    otp.DigitsSix,
			Algorithm: otp.AlgorithmSHA1,
		})
		if err != nil {
			t.Fatalf("GenerateCodeCustom failed: %v", err)
		}
		return code
	}

	// Pick a timestamp squarely inside a 30s window (1700000010 % 30 == 20, last second is 1700000019? Let's compute exact multiple)
	baseStep := int64(56_666_667) // 56,666,667 * 30 = 1,700,000,010
	windowStart := time.Unix(baseStep*30, 0).UTC()
	windowEnd := time.Unix(baseStep*30+29, 0).UTC()
	nextWindowStart := time.Unix((baseStep+1)*30, 0).UTC()
	prevWindowMid := time.Unix((baseStep-1)*30+15, 0).UTC()

	currentCode := genCode(windowEnd)
	prevCode := genCode(prevWindowMid)
	nextCode := genCode(nextWindowStart)

	// 1. Exact current window passes (including formatted with space "123 456")
	ok, step, err := VerifyTOTPCodeStrict(secret, currentCode[:3]+" "+currentCode[3:], windowStart)
	if err != nil || !ok || step != baseStep {
		t.Fatalf("current window code should pass: got (ok=%v, step=%d, err=%v)", ok, step, err)
	}

	// 2. Previous window (T-1) is rejected immediately (Skew: 0)
	if ok, _, err := VerifyTOTPCodeStrict(secret, prevCode, windowStart); err != nil || ok {
		t.Fatalf("previous window code must be rejected with Skew=0: got (ok=%v, err=%v)", ok, err)
	}

	// 3. Next window (T+1) is rejected immediately (Skew: 0)
	if ok, _, err := VerifyTOTPCodeStrict(secret, nextCode, windowEnd); err != nil || ok {
		t.Fatalf("future window code must be rejected with Skew=0: got (ok=%v, err=%v)", ok, err)
	}

	// 4. Exact boundary: code valid at second 29 MUST fail 1 second later at second 30!
	if ok, _, err := VerifyTOTPCodeStrict(secret, currentCode, nextWindowStart); err != nil || ok {
		t.Fatalf("expired code 1s past boundary must be rejected immediately: got (ok=%v, err=%v)", ok, err)
	}
}
