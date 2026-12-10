package user

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"time"
)

const resetTokenTTL = 15 * time.Minute

func HashResetToken(rawToken string) string {
	// hashed with sha256
	hashed := sha256.Sum256([]byte(rawToken))

	// turn the byte to string
	return hex.EncodeToString(hashed[:])
}

func GenerateResetToken() (string, string, error) {
	// create / fill raw token
	rawToken := make([]byte, 32)
	if _, err := rand.Read(rawToken); err != nil {
		return "", "", err
	}

	base64RawToken := base64.RawURLEncoding.EncodeToString(rawToken)

	// return the raw and hashed
	return base64RawToken, HashResetToken(base64RawToken), nil
}
