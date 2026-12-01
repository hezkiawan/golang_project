package payloadcrypto

import (
	"errors"
	"os"
)

// RequiredFromEnv reads ENC_REQUIRED. "false" turns encryption off, but only
// outside production: with APP_ENV=production the service refuses to start.
func RequiredFromEnv() (bool, error) {
	required := os.Getenv("ENC_REQUIRED") != "false"

	if !required && os.Getenv("APP_ENV") == "production" {
		return false, errors.New("ENC_REQUIRED=false is not allowed when APP_ENV=production")
	}

	return required, nil
}
