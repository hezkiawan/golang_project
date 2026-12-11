package storage

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	gcs "cloud.google.com/go/storage"
)

func TestDownloadTTLFromEnv(t *testing.T) {
	t.Setenv("MEDIA_URL_TTL_SECONDS", "")
	if got := DownloadTTLFromEnv(); got != DefaultDownloadTTL {
		t.Fatalf("empty env: got %v, want %v", got, DefaultDownloadTTL)
	}

	t.Setenv("MEDIA_URL_TTL_SECONDS", "20")
	if got := DownloadTTLFromEnv(); got != 20*time.Second {
		t.Fatalf("20s env: got %v, want 20s", got)
	}

	t.Setenv("MEDIA_URL_TTL_SECONDS", "5")
	if got := DownloadTTLFromEnv(); got != DefaultDownloadTTL {
		t.Fatalf("too small (5s): got %v, want default %v", got, DefaultDownloadTTL)
	}

	t.Setenv("MEDIA_URL_TTL_SECONDS", "9999999")
	if got := DownloadTTLFromEnv(); got != DefaultDownloadTTL {
		t.Fatalf("over 7d: got %v, want default %v", got, DefaultDownloadTTL)
	}
}

func TestValidateServiceMedia(t *testing.T) {
	cases := []struct {
		name      string
		ct        string
		size      int64
		wantType  string
		wantExt   string
		wantError bool
	}{
		{"valid jpeg", "image/jpeg", 1024, "image", ".jpg", false},
		{"valid png uppercase", " IMAGE/PNG ", MaxImageBytes, "image", ".png", false},
		{"image too large", "image/webp", MaxImageBytes + 1, "", "", true},
		{"valid mp4", "video/mp4", 10 * BytesPerMB, "video", ".mp4", false},
		{"video too large", "video/webm", MaxVideoBytes + 1, "", "", true},
		{"unsupported pdf", "application/pdf", 1024, "", "", true},
		{"zero bytes", "image/png", 0, "", "", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mediaType, ext, err := ValidateServiceMedia(tc.ct, tc.size)
			if (err != nil) != tc.wantError {
				t.Fatalf("got err=%v, wantError=%v", err, tc.wantError)
			}
			if mediaType != tc.wantType || ext != tc.wantExt {
				t.Fatalf("got (%q, %q), want (%q, %q)", mediaType, ext, tc.wantType, tc.wantExt)
			}
		})
	}
}

func TestValidateAvatar(t *testing.T) {
	if ext, err := ValidateAvatar("image/webp", MaxAvatarBytes); err != nil || ext != ".webp" {
		t.Fatalf("valid avatar: got (%q, %v)", ext, err)
	}
	if _, err := ValidateAvatar("image/png", MaxAvatarBytes+1); err == nil {
		t.Fatal("avatar over 2 MB must fail")
	}
	if _, err := ValidateAvatar("video/mp4", 1024); err == nil {
		t.Fatal("video avatar must fail")
	}
}

func TestNewObjectKey(t *testing.T) {
	k1, err := NewObjectKey("/services/4/", ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	k2, err := NewObjectKey("services/4", ".jpg")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(k1, "services/4/") || !strings.HasSuffix(k1, ".jpg") {
		t.Fatalf("unexpected key shape: %q", k1)
	}
	if k1 == k2 {
		t.Fatal("two generated object keys must not collide")
	}
}

// Verifies GCS V4 RSA-SHA256 URL signing locally with an ephemeral RSA key (no network calls).
func TestGCSV4SignedURLFormat(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	})

	signed, err := gcs.SignedURL("homefix-test-bucket", "services/4/demo.mp4", &gcs.SignedURLOptions{
		GoogleAccessID: "test-sa@homefix-test.iam.gserviceaccount.com",
		PrivateKey:     pemBytes,
		Scheme:         gcs.SigningSchemeV4,
		Method:         http.MethodPut,
		ContentType:    "video/mp4",
		Expires:        time.Now().Add(5 * time.Minute),
	})
	if err != nil {
		t.Fatalf("SignedURL failed: %v", err)
	}

	parsed, err := url.Parse(signed)
	if err != nil {
		t.Fatal(err)
	}
	q := parsed.Query()
	if q.Get("X-Goog-Algorithm") != "GOOG4-RSA-SHA256" {
		t.Fatalf("unexpected algorithm: %q", q.Get("X-Goog-Algorithm"))
	}
	if !strings.Contains(q.Get("X-Goog-SignedHeaders"), "content-type") {
		t.Fatalf("PUT URL must bind content-type header, got %q", q.Get("X-Goog-SignedHeaders"))
	}
	if q.Get("X-Goog-Signature") == "" {
		t.Fatal("missing X-Goog-Signature")
	}
}
