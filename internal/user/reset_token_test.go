package user

import (
	"strings"
	"testing"
	"time"
)

func TestGenerateAndHashResetToken(t *testing.T) {
	// Generate several tokens to be confident none contain URL-breaking chars (+, /, =)
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		raw, hash, err := GenerateResetToken()
		if err != nil {
			t.Fatalf("GenerateResetToken failed: %v", err)
		}
		if len(raw) < 40 {
			t.Fatalf("raw token too short (%d chars): %q", len(raw), raw)
		}
		if strings.ContainsAny(raw, "+/=") {
			t.Fatalf("raw token must be URL-safe (use RawURLEncoding), got %q", raw)
		}
		if len(hash) != 64 {
			t.Fatalf("SHA-256 hex hash must be 64 chars, got %d (%q)", len(hash), hash)
		}
		if HashResetToken(raw) != hash {
			t.Fatal("HashResetToken(raw) must match returned hash")
		}
		if raw == hash {
			t.Fatal("raw token and stored hash must never be equal")
		}
		if seen[raw] {
			t.Fatal("duplicate token generated")
		}
		seen[raw] = true
	}
}

func TestRenderPasswordResetEmail(t *testing.T) {
	url := "http://localhost:3000/reset-password?token=abc_123-xyz"
	html, err := RenderPasswordResetEmail("<script>alert(1)</script>", url, 15*time.Minute)
	if err != nil {
		t.Fatalf("RenderPasswordResetEmail failed: %v", err)
	}
	if !strings.Contains(html, url) {
		t.Fatal("rendered email does not contain reset URL")
	}
	if strings.Contains(html, "<script>") {
		t.Fatal("username was not HTML-escaped")
	}
	if !strings.Contains(html, "15 minutes") {
		t.Fatal("rendered email does not show expiry duration")
	}
}
