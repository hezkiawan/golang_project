package user

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"os"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

const (
	mfaIssuer        = "HomeFix"
	mfaPeriodSeconds = 30
	mfaChallengeTTL  = 5 * time.Minute
	mfaPurposeSetup  = "mfa_setup"
	mfaPurposeVerify = "mfa_verify"
)

var ErrInvalidMFAChallenge = errors.New("mfa session expired or invalid; please log in again")

// LoadMFAKeyFromEnv decodes the 32-byte (64-char hex) AES-256-GCM key from MFA_ENCRYPTION_KEY.
func LoadMFAKeyFromEnv() ([]byte, error) {
	raw := strings.TrimSpace(os.Getenv("MFA_ENCRYPTION_KEY"))
	if raw == "" {
		return nil, errors.New("MFA_ENCRYPTION_KEY must be set in .env")
	}
	//  decode string to hexadecimal and verify len(key) == 32 (AES-256 requires 32 bytes).
	mfaKey, err := hex.DecodeString(raw)
	if err != nil {
		return nil, fmt.Errorf("decode MFA_ENCRYPTION_KEY: %w", err)
	}

	if len(mfaKey) != 32 {
		return nil, fmt.Errorf("MFA_ENCRYPTION_KEY must decode to exactly 32 bytes, got %d", len(mfaKey))
	}
	return mfaKey, nil
}

// EncryptMFASecret encrypts the Base32 TOTP secret with AES-256-GCM (random 12-byte nonce prepended).
func EncryptMFASecret(key []byte, plaintext string) (string, error) {
	// create a new AES cipher object -> like the cipher engine,  doestn encrypt anyting yet till given data
	// AES encrypt 16 bytes at a time thats why its a block
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	// GCM is an AES wrapper to handle arbitrary-length data.
	// AES engine + nonce handling + auth tag + variable length encryption
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	// nonce (number used once) -> AES key + plaintext + nonce = ciphertext + auth tag
	nonce := make([]byte, gcm.NonceSize()) //12 bytes -> gcm must 12 bytes

	// fill nonce with random bytes - > different everytim
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}

	// create the cipher text in byte
	// append cipher text to the nonce -> so that decryption knows nonce
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)

	// base64 encode the cipher text
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptMFASecret decrypts a base64 AES-256-GCM ciphertext produced by EncryptMFASecret.
func DecryptMFASecret(key []byte, encoded string) (string, error) {
	// decode to bytes
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", err
	}

	// create new AES cipher block
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}

	// create new GCM Wrapper
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}

	// it is impossible for the cipher text to be shorter than nonce since we append from nonce
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("invalid ciphertext")
	}

	// split nonce, cipher text, remember we store (nonce || ciphertext || tag)
	nonce := raw[:gcm.NonceSize()]
	ciphertext := raw[gcm.NonceSize():]

	// decrypt
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("decrypt MFA secret: %w", err)
	}

	// return plaintext as string
	return string(plaintext), nil
}

// mfaChallengeKey derives a separate signing key from JWT_SECRET so a challenge JWT
// can NEVER be accepted by AuthMiddleware as a real session cookie.
func mfaChallengeKey(jwtSecret []byte) []byte {
	// create new byte slice by appending and hash it
	sum := sha256.Sum256(append([]byte("homefix-mfa:"), jwtSecret...))
	// converts array to slice -> [32]byte to []byte
	return sum[:]
}

func SignMFAChallenge(jwtSecret []byte, userID int64, purpose string) (string, error) {
	// jwto map claims is jwt payload
	claims := jwt.MapClaims{
		"sub":     userID,
		"purpose": purpose,
		"exp":     time.Now().Add(mfaChallengeTTL).Unix(),
	}

	// create new jwt token
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// signed the token
	signedToken, err := token.SignedString(mfaChallengeKey(jwtSecret))
	if err != nil {
		return "", err
	}

	return signedToken, nil
}

func VerifyMFAChallenge(jwtSecret []byte, tokenStr, expectedPurpose string) (int64, error) {
	// parse the jwt -> given jwt string, verifies signature, reconstruct token's claims
	// remember keyFunc
	token, err := jwt.Parse(tokenStr, func(t *jwt.Token) (any, error) {
		// check signing algorithm -> harus HMAC (HS256, HS384, HS512)
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return mfaChallengeKey(jwtSecret), nil
	})

	// check error and token valadity
	if err != nil || !token.Valid {
		return 0, ErrInvalidMFAChallenge
	}

	// extract claims map
	claims, ok := token.Claims.(jwt.MapClaims)
	if !ok {
		return 0, ErrInvalidMFAChallenge
	}

	// 1. check purpose
	purpose, ok := claims["purpose"].(string)
	if !ok || purpose != expectedPurpose {
		return 0, ErrInvalidMFAChallenge
	}

	// 2. extract sub a.k.a user id
	sub, ok := claims["sub"].(float64)
	if !ok || int64(sub) <= 0 {
		return 0, ErrInvalidMFAChallenge
	}

	return int64(sub), nil
}

// GenerateTOTPSetup generates a new RFC 6238 TOTP secret and a 200x200 PNG QR data URL.
func GenerateTOTPSetup(accountName string) (secret string, qrDataURL string, err error) {
	// gerate totp key using totp library
	// key = secret + issuer + account name + otpauth:// URI +  QR Generator
	key, err := totp.Generate(totp.GenerateOpts{
		Issuer:      mfaIssuer,
		AccountName: accountName,
		Period:      mfaPeriodSeconds,
		Digits:      otp.DigitsSix,
		Algorithm:   otp.AlgorithmSHA1,
	})
	if err != nil {
		return "", "", err
	}

	// generate QR
	img, err := key.Image(200, 200)
	if err != nil {
		return "", "", err
	}
	//encode png to bytes
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return "", "", err
	}

	// create dataURL (base64 encode)
	// secrete will be immediately encrypted
	// Google Authenticator scans the QR, extracts the otpauth:// information encoded inside it, and stores the secret automatically.
	dataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	return key.Secret(), dataURL, nil
}

// VerifyTOTPCodeStrict validates a 6-digit TOTP code with Skew: 0 (immediate expiry, zero grace window)
// and returns the exact 30-second time step so the caller can prevent same-window replays in Postgres.
func VerifyTOTPCodeStrict(secret, code string, now time.Time) (ok bool, step int64, err error) {
	// 1. clean the code -> user input code, remove leading space trailing space, any space
	// length must be 6
	cleanCode := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if len(cleanCode) != 6 {
		return false, 0, nil
	}

	// 2. convert time format to UTC for consistency
	utc := now.UTC()

	// 3. validate / verification
	valid, err := totp.ValidateCustom(cleanCode, secret, utc, totp.ValidateOpts{
		Period:    mfaPeriodSeconds, // the time window
		Skew:      0,                //strict: reject previous (T-1) and next (T+1) windows immediately!
		Digits:    otp.DigitsSix,
		Algorithm: otp.AlgorithmSHA1,
	})

	// 4. step -> time window as a stamp
	currStep := utc.Unix() / mfaPeriodSeconds

	return valid, currStep, err
}
