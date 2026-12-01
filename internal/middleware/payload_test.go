package middleware

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang-microservice-practice/internal/payloadcrypto"

	jose "github.com/go-jose/go-jose/v4"
	"github.com/gofiber/fiber/v3"
)

const testKID = "test-kid"

// newTestApp builds a tiny Fiber app with the middleware and two echo routes.
func newTestApp(t *testing.T, required bool) (*fiber.App, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}

	app := fiber.New()
	app.Use(PayloadEncryption(key, testKID, required, payloadcrypto.NewReplayGuard(2*time.Minute)))

	// POST echoes the body it received, so we can see what the controller saw
	app.Post("/echo", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"got": string(c.Body())})
	})
	app.Get("/hello", func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"msg": "hello"})
	})

	return app, key
}

// makeEnvelope does what the browser will do in M2: encrypt the envelope to the public key.
// It returns the JWE string and the response key rk.
func makeEnvelope(t *testing.T, pub *rsa.PublicKey, alg jose.KeyAlgorithm, kid string, iat int64, jti string, body string) (string, []byte) {
	t.Helper()
	rk := make([]byte, 32)
	if _, err := rand.Read(rk); err != nil {
		t.Fatal(err)
	}

	env := payloadcrypto.Envelope{IAT: iat, JTI: jti, RK: base64.RawURLEncoding.EncodeToString(rk)}
	if body != "" {
		env.Body = json.RawMessage(body)
	}
	plain, _ := json.Marshal(env)

	enc, err := jose.NewEncrypter(jose.A256GCM, jose.Recipient{Algorithm: alg, Key: pub, KeyID: kid}, nil)
	if err != nil {
		t.Fatal(err)
	}
	jwe, err := enc.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := jwe.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return compact, rk
}

// openResponse decrypts a response the way the browser will.
func openResponse(t *testing.T, res *http.Response, rk []byte) string {
	t.Helper()
	raw, _ := io.ReadAll(res.Body)
	jwe, err := jose.ParseEncryptedCompact(string(raw), []jose.KeyAlgorithm{jose.DIRECT}, []jose.ContentEncryption{jose.A256GCM})
	if err != nil {
		t.Fatalf("response is not a JWE: %s", raw)
	}
	plain, err := jwe.Decrypt(rk)
	if err != nil {
		t.Fatal(err)
	}
	return string(plain)
}

func postJOSE(app *fiber.App, compact string) (*http.Response, error) {
	req := httptest.NewRequest(http.MethodPost, "/echo", strings.NewReader(compact))
	req.Header.Set("Content-Type", "application/jose")
	return app.Test(req)
}

func TestRoundTripPost(t *testing.T) {
	app, key := newTestApp(t, true)
	compact, rk := makeEnvelope(t, &key.PublicKey, jose.RSA_OAEP_256, testKID, time.Now().Unix(), "jti-1", `{"name":"Hezki"}`)

	res, err := postJOSE(app, compact)
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "application/jose" {
		t.Fatalf("status %d, content type %q", res.StatusCode, res.Header.Get("Content-Type"))
	}

	got := openResponse(t, res, rk)
	if !strings.Contains(got, `{\"name\":\"Hezki\"}`) {
		t.Fatalf("controller did not see the plain body: %s", got)
	}
}

func TestRoundTripGetWithHeader(t *testing.T) {
	app, key := newTestApp(t, true)
	compact, rk := makeEnvelope(t, &key.PublicKey, jose.RSA_OAEP_256, testKID, time.Now().Unix(), "jti-2", "")

	req := httptest.NewRequest(http.MethodGet, "/hello", nil)
	req.Header.Set("X-Enc-Envelope", compact)
	res, err := app.Test(req)
	if err != nil {
		t.Fatal(err)
	}
	if got := openResponse(t, res, rk); got != `{"msg":"hello"}` {
		t.Fatalf("got %s", got)
	}
}

func TestTamperedCiphertext(t *testing.T) {
	app, key := newTestApp(t, true)
	compact, _ := makeEnvelope(t, &key.PublicKey, jose.RSA_OAEP_256, testKID, time.Now().Unix(), "jti-3", `{"a":1}`)

	// change one character in part 4 (the ciphertext)
	parts := strings.Split(compact, ".")
	c := []byte(parts[3])
	if c[0] == 'A' {
		c[0] = 'B'
	} else {
		c[0] = 'A'
	}
	parts[3] = string(c)

	res, _ := postJOSE(app, strings.Join(parts, "."))
	if res.StatusCode != 400 {
		t.Fatalf("want 400, got %d", res.StatusCode)
	}
}

func TestOldIat(t *testing.T) {
	app, key := newTestApp(t, true)
	old := time.Now().Add(-5 * time.Minute).Unix()
	compact, _ := makeEnvelope(t, &key.PublicKey, jose.RSA_OAEP_256, testKID, old, "jti-4", `{"a":1}`)

	res, _ := postJOSE(app, compact)
	if res.StatusCode != 400 {
		t.Fatalf("want 400, got %d", res.StatusCode)
	}
}

func TestReplay(t *testing.T) {
	app, key := newTestApp(t, true)
	compact, _ := makeEnvelope(t, &key.PublicKey, jose.RSA_OAEP_256, testKID, time.Now().Unix(), "jti-5", `{"a":1}`)

	first, _ := postJOSE(app, compact)
	second, _ := postJOSE(app, compact) // the exact same bytes again
	if first.StatusCode != 200 || second.StatusCode != 400 {
		t.Fatalf("want 200 then 400, got %d then %d", first.StatusCode, second.StatusCode)
	}
}

func TestWrongAlgorithm(t *testing.T) {
	app, key := newTestApp(t, true)
	// RSA_OAEP (SHA-1) is a real algorithm, but not on our allowlist
	compact, _ := makeEnvelope(t, &key.PublicKey, jose.RSA_OAEP, testKID, time.Now().Unix(), "jti-6", `{"a":1}`)

	res, _ := postJOSE(app, compact)
	if res.StatusCode != 400 {
		t.Fatalf("want 400, got %d", res.StatusCode)
	}
}

func TestWrongKid(t *testing.T) {
	app, key := newTestApp(t, true)
	compact, _ := makeEnvelope(t, &key.PublicKey, jose.RSA_OAEP_256, "old-kid", time.Now().Unix(), "jti-7", `{"a":1}`)

	res, _ := postJOSE(app, compact)
	if res.StatusCode != 400 {
		t.Fatalf("want 400, got %d", res.StatusCode)
	}
}

func TestMissingEnvelope(t *testing.T) {
	// required = true: a plain request is refused
	app, _ := newTestApp(t, true)
	req := httptest.NewRequest(http.MethodGet, "/hello", nil)
	res, _ := app.Test(req)
	if res.StatusCode != 400 {
		t.Fatalf("required: want 400, got %d", res.StatusCode)
	}

	// required = false: a plain request passes (development only)
	devApp, _ := newTestApp(t, false)
	res, _ = devApp.Test(httptest.NewRequest(http.MethodGet, "/hello", nil))
	if res.StatusCode != 200 {
		t.Fatalf("not required: want 200, got %d", res.StatusCode)
	}
}