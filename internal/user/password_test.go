package user

import (
	"encoding/base64"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/argon2"
	"golang.org/x/crypto/bcrypt"
)

func TestValidatePassword(t *testing.T) {
	cases := []struct {
		name       string
		pw         string
		userInputs []string
		wantErr    bool
	}{
		{"too short (14 chars)", "tr0ub4dour!9xQ", nil, true},
		{"exact minimum (15 chars, strong)", "m9!kQ7#pL2vR8zW", nil, false},
		{"passphrase with spaces", "purple giraffe 92! bicycle", nil, false},
		{"4 emojis (16 bytes, only 4 runes)", "🔐🔐🔐🔐", nil, true},
		{"exact max (128 bytes, strong)", "m9!kQ7#pL2vR8zW-" + strings.Repeat("x7!q", 28), nil, false},
		{"over max (129 bytes)", "m9!kQ7#pL2vR8zW-" + strings.Repeat("x7!q", 28) + "Z", nil, true},
		{"33 emojis (132 bytes, 33 runes)", strings.Repeat("🔐", 33), nil, true},
		// zxcvbn weak-pattern catches (15+ chars, yet trivially guessable)
		{"repetitive characters", strings.Repeat("a", 15), nil, true},
		{"numeric sequence", "123456789012345", nil, true},
		{"contains user email", "hezki@example.com", []string{"hezki", "hezki@example.com"}, true},
		{"contains app name", "homefixhomefix1", nil, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ValidatePassword(tc.pw, tc.userInputs...)
			if (err != nil) != tc.wantErr {
				t.Fatalf("ValidatePassword(%q): got err=%v, wantErr=%v", tc.pw, err, tc.wantErr)
			}
		})
	}
}

func TestHashAndVerifyArgon2id(t *testing.T) {
	pw := "correct horse battery staple"

	h1, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	h2, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("second HashPassword failed: %v", err)
	}

	if !strings.HasPrefix(h1, "$argon2id$v=19$m=19456,t=2,p=1$") {
		t.Fatalf("unexpected PHC prefix: %s", h1)
	}
	if h1 == h2 {
		t.Fatal("two hashes of the same password must use different random salts")
	}

	ok, needsRehash, err := VerifyPassword(h1, pw)
	if err != nil || !ok || needsRehash {
		t.Fatalf("valid password: got (ok=%v, needsRehash=%v, err=%v), want (true, false, nil)", ok, needsRehash, err)
	}

	ok, needsRehash, err = VerifyPassword(h1, "wrong password that is long enough")
	if err != nil || ok || needsRehash {
		t.Fatalf("wrong password: got (ok=%v, needsRehash=%v, err=%v), want (false, false, nil)", ok, needsRehash, err)
	}
}

func TestVerifyLegacyBcrypt(t *testing.T) {
	pw := "legacy-user-password"
	bcryptHash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("bcrypt hash failed: %v", err)
	}

	ok, needsRehash, err := VerifyPassword(string(bcryptHash), pw)
	if err != nil || !ok || !needsRehash {
		t.Fatalf("legacy bcrypt match: got (ok=%v, needsRehash=%v, err=%v), want (true, true, nil)", ok, needsRehash, err)
	}

	ok, needsRehash, err = VerifyPassword(string(bcryptHash), "not-the-password")
	if err != nil || ok || needsRehash {
		t.Fatalf("legacy bcrypt mismatch: got (ok=%v, needsRehash=%v, err=%v), want (false, false, nil)", ok, needsRehash, err)
	}
}

func TestVerifyArgon2idOutdatedParamsNeedsRehash(t *testing.T) {
	pw := "correct horse battery staple"
	salt := []byte("0123456789abcdef")
	// Simulate an older Argon2id hash with lower memory (8 MiB, t=1, p=1)
	oldKey := argon2.IDKey([]byte(pw), salt, 1, 8*1024, 1, 32)
	oldHash := fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s",
		argon2.Version, 8*1024, 1, 1,
		base64.RawStdEncoding.EncodeToString(salt),
		base64.RawStdEncoding.EncodeToString(oldKey),
	)

	ok, needsRehash, err := VerifyPassword(oldHash, pw)
	if err != nil || !ok || !needsRehash {
		t.Fatalf("outdated params: got (ok=%v, needsRehash=%v, err=%v), want (true, true, nil)", ok, needsRehash, err)
	}
}

func TestVerifyInvalidAndTamperedHashes(t *testing.T) {
	pw := "correct horse battery staple"
	h, err := HashPassword(pw)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	// Tamper with the last character of the stored hash
	last := h[len(h)-1]
	if last == 'A' {
		last = 'B'
	} else {
		last = 'A'
	}
	tampered := h[:len(h)-1] + string(last)
	ok, _, _ := VerifyPassword(tampered, pw)
	if ok {
		t.Fatal("tampered hash must not verify")
	}

	badHashes := []string{
		"plain-text-password",
		"$argon2id$bad",
		"$argon2id$v=19$m=0,t=0,p=0$c2FsdA$aGFzaA", // zero params must error, not panic
	}
	for _, bad := range badHashes {
		ok, _, err := VerifyPassword(bad, pw)
		if ok || err == nil {
			t.Fatalf("bad hash %q: got (ok=%v, err=%v), want (false, non-nil err)", bad, ok, err)
		}
	}
}
