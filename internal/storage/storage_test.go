package storage

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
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

func TestMaxBytesForMediaType(t *testing.T) {
	if got := MaxBytesForMediaType("image"); got != MaxImageBytes {
		t.Fatalf("image max bytes: got %d, want %d", got, MaxImageBytes)
	}
	if got := MaxBytesForMediaType("video"); got != MaxVideoBytes {
		t.Fatalf("video max bytes: got %d, want %d", got, MaxVideoBytes)
	}
	if got := MaxBytesForMediaType("unknown"); got != 0 {
		t.Fatalf("unknown max bytes: got %d, want 0", got)
	}
}

// Verifies GCS V4 Signed POST Policy locally with an ephemeral RSA key (no network calls).
func TestGCSV4SignedPostPolicyFormat(t *testing.T) {
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(priv),
	})

	policy, err := gcs.GenerateSignedPostPolicyV4("homefix-test-bucket", "services/4/demo.jpg", &gcs.PostPolicyV4Options{
		GoogleAccessID: "test-sa@homefix-test.iam.gserviceaccount.com",
		PrivateKey:     pemBytes,
		Expires:        time.Now().Add(5 * time.Minute),
		Fields: &gcs.PolicyV4Fields{
			ContentType: "image/jpeg",
		},
		Conditions: []gcs.PostPolicyV4Condition{
			gcs.ConditionContentLengthRange(1, uint64(MaxImageBytes)),
		},
	})
	if err != nil {
		t.Fatalf("GenerateSignedPostPolicyV4 failed: %v", err)
	}

	if !strings.Contains(policy.URL, "homefix-test-bucket") {
		t.Fatalf("unexpected policy URL: %q", policy.URL)
	}
	if policy.Fields["key"] != "services/4/demo.jpg" {
		t.Fatalf("unexpected key field: %q", policy.Fields["key"])
	}
	if policy.Fields["content-type"] != "image/jpeg" {
		t.Fatalf("unexpected content-type field: %q (all fields: %v)", policy.Fields["content-type"], policy.Fields)
	}
	if policy.Fields["x-goog-signature"] == "" || policy.Fields["policy"] == "" {
		t.Fatal("missing policy or x-goog-signature field")
	}

	// Decode the base64 JSON policy and verify content-length-range is locked inside
	decoded, err := base64.StdEncoding.DecodeString(policy.Fields["policy"])
	if err != nil {
		t.Fatalf("decode base64 policy: %v", err)
	}
	policyJSON := string(decoded)
	if !strings.Contains(policyJSON, `"content-length-range",1,5242880`) {
		t.Fatalf("policy JSON missing content-length-range condition: %s", policyJSON)
	}
	if !strings.Contains(strings.ToLower(policyJSON), `"content-type":"image/jpeg"`) {
		t.Fatalf("policy JSON missing content-type condition: %s", policyJSON)
	}
}

// Verifies magic-byte sniffing covers all 5 allowed media types (including ftypisom MP4s!) and catches spoofed PDFs.
func TestDetectContentTypeMagicBytes(t *testing.T) {
	cases := []struct {
		name string
		head []byte
		want string
	}{
		{"jpeg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F'}, "image/jpeg"},
		{"png", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, "image/png"},
		{"webp", []byte{'R', 'I', 'F', 'F', 0x24, 0x00, 0x00, 0x00, 'W', 'E', 'B', 'P', 'V', 'P', '8', ' '}, "image/webp"},
		{"webm", []byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x82, 0x84, 'w', 'e', 'b', 'm'}, "video/webm"},
		{"mp4 (isom)", []byte{0x00, 0x00, 0x00, 0x18, 'f', 't', 'y', 'p', 'i', 's', 'o', 'm', 0x00, 0x00, 0x02, 0x00, 'i', 's', 'o', 'm', 'i', 's', 'o', '2'}, "video/mp4"},
		{"spoofed pdf", []byte("%PDF-1.7\n1 0 obj"), "application/pdf"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := DetectMediaContentType(tc.head); got != tc.want {
				t.Fatalf("DetectMediaContentType(%s): got %q, want %q", tc.name, got, tc.want)
			}
		})
	}
}
