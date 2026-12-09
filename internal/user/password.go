package user

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/trustelem/zxcvbn"
	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

// based on OWASP standard
const (
	minPasswordLen   = 15
	maxPasswordBytes = 128 // argon2id protection from DoS
	minPasswordScore = 3   // zxcvbn score 0-4; 3 = "safely unguessable"

	// OWASP Argon2id minimum baseline (m=19 MiB, t=2, p=1)
	argonMemory  uint32 = 19 * 1024
	argonTime    uint32 = 2
	argonThreads uint8  = 1
	argonKeyLen  uint32 = 32
	argonSaltLen        = 16
)

// ValidatePassword enforces OWASP length bounds plus zxcvbn strength estimation.
// Pass user-specific terms (e.g. username, email) so passwords containing them are penalized.
func ValidatePassword(password string, userInputs ...string) error {
	if utf8.RuneCountInString(password) < minPasswordLen {
		return errors.New("password must be at least 15 characters")
	}

	if len(password) > maxPasswordBytes {
		return errors.New("password must be at most 128 bytes")
	}

	inputs := []string{"homefix"}
	for _, s := range userInputs {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			inputs = append(inputs, trimmed)
		}
	}

	if zxcvbn.PasswordStrength(password, inputs).Score < minPasswordScore {
		return errors.New("password is too weak or predictable; try a less common passphrase")
	}

	return nil
}

func HashPassword(password string) (string, error) {
	// make the salt
	salt := make([]byte, argonSaltLen)

	// fill the salt with random bytes
	_, err := rand.Read(salt)
	if err != nil {
		return "", err
	}

	// base64 encode salt
	base64Salt := base64.RawStdEncoding.EncodeToString(salt)

	// hash the password with argon settings
	hash := argon2.IDKey([]byte(password), salt, argonTime, argonMemory, argonThreads, argonKeyLen)

	// convert hashed password to base64
	based64Hash := base64.RawStdEncoding.EncodeToString(hash)

	// standard text format for storing password hash called PHC
	formattedHash := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads, base64Salt, based64Hash)

	return formattedHash, nil
}

func VerifyPassword(encodedHash string, password string) (ok bool, needsRehash bool, err error) {
	// 1. Legacy bcrypt hashes ($2a$, $2b$, $2y$)
	if strings.HasPrefix(encodedHash, "$2a$") || strings.HasPrefix(encodedHash, "$2b$") || strings.HasPrefix(encodedHash, "$2y$") {
		err := bcrypt.CompareHashAndPassword([]byte(encodedHash), []byte(password))
		if err == nil {
			return true, true, nil
		}

		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return false, false, nil
		}

		return false, false, err
	}

	// 2. Vefification for argon2id
	if strings.HasPrefix(encodedHash, "$argon2id$") {
		// split the encoded hash to get the params
		parts := strings.Split(encodedHash, "$")

		// there are exactly 6 params -> version, memory, time, threads, salt, the hash
		if len(parts) != 6 {
			return false, false, errors.New("invalid argon2id format")
		}

		// check argonid version
		var version int
		if _, err := fmt.Sscanf(parts[2], "v=%d", &version); err != nil || version != argon2.Version {
			return false, false, errors.New("unsupported argon2id version")
		}

		// check memory, time, threads
		var memory, iterations uint32
		var threads uint8
		if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &memory, &iterations, &threads); err != nil {
			return false, false, errors.New("invalid argon2id parameters")
		}

		// decode salt to bytes
		salt, err := base64.RawStdEncoding.DecodeString(parts[4])
		if err != nil {
			return false, false, err
		}

		// decode hash to bytes
		expectedHash, err := base64.RawStdEncoding.DecodeString(parts[5])
		if err != nil {
			return false, false, err
		}

		// check if params == 0, because .IDkey will panic if it is == 0
		if memory == 0 || iterations == 0 || threads == 0 || len(expectedHash) == 0 {
			return false, false, errors.New("params are empty")
		}
		
		// recompute plain password using the stored argon2id params
		recomputedHash := argon2.IDKey([]byte(password), salt, iterations, memory, threads, uint32(len(expectedHash)))

		// contatnTimeCompare comparese every byte immediately regardless mismatch
		if subtle.ConstantTimeCompare(recomputedHash, expectedHash) == 1 {
			// check if the params that came from encoded hash same as constants if not rehash
			if memory != argonMemory || iterations != argonTime || threads != argonThreads {
				return true, true, nil
			}
			return true, false, nil
		}

		return false, false, nil
	}

	return false, false, errors.New("unknown password hash format")
}
