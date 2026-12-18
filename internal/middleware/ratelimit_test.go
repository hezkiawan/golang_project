package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
)

func TestRateLimit_TrustedCloudflareProxySeparatesClientIPs(t *testing.T) {
	// Trust only loopback (which fiber app.Test uses as 0.0.0.0? Test explicit CIDR via real RemoteAddr check)
	app := fiber.New(FiberConfig(true, "CF-Connecting-IP", []string{"0.0.0.0/0"}))
	app.Get("/ping", RateLimitByIP(2, time.Minute, "too fast"), func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"ip": c.IP()})
	})

	doReq := func(cfIP string) int {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("CF-Connecting-IP", cfIP)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// Client A gets 2 allowed, 3rd blocked (429)
	if got := doReq("203.0.113.10"); got != http.StatusOK {
		t.Fatalf("client A #1: got %d, want 200", got)
	}
	if got := doReq("203.0.113.10"); got != http.StatusOK {
		t.Fatalf("client A #2: got %d, want 200", got)
	}
	if got := doReq("203.0.113.10"); got != http.StatusTooManyRequests {
		t.Fatalf("client A #3: got %d, want 429", got)
	}

	// Client B behind the same Cloudflare proxy still gets its own fresh bucket!
	if got := doReq("203.0.113.20"); got != http.StatusOK {
		t.Fatalf("client B #1: got %d, want 200 (must not share bucket with Client A)", got)
	}
}

func TestRateLimit_UntrustedProxyCannotSpoofCFHeader(t *testing.T) {
	// Trust ONLY Cloudflare CIDR 173.245.48.0/20; app.Test peer (0.0.0.0) is NOT trusted.
	app := fiber.New(FiberConfig(true, "CF-Connecting-IP", []string{"173.245.48.0/20"}))
	app.Get("/ping", RateLimitByIP(2, time.Minute, "too fast"), func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"ip": c.IP()})
	})

	// Attacker rotates fake CF-Connecting-IP headers on every request.
	// Because peer is untrusted, Fiber MUST ignore the header and fall back to RemoteIP -> 3rd hits 429!
	fakeIPs := []string{"1.1.1.1", "2.2.2.2", "3.3.3.3"}
	for i, fake := range fakeIPs {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.Header.Set("CF-Connecting-IP", fake)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		resp.Body.Close()

		want := http.StatusOK
		if i == 2 {
			want = http.StatusTooManyRequests
		}
		if resp.StatusCode != want {
			t.Fatalf("spoof attempt #%d (fake IP %s): got %d, want %d", i+1, fake, resp.StatusCode, want)
		}
	}
}

func TestRateLimitByUserID_SeparatesUsersOnSameIP(t *testing.T) {
	app := fiber.New()
	// Simulated authMiddleware placing userId in c.Locals from a test header
	fakeAuth := func(c fiber.Ctx) error {
		if c.Get("X-Test-User") == "alice" {
			c.Locals("userId", int64(1))
		} else {
			c.Locals("userId", int64(2))
		}
		return c.Next()
	}

	app.Put("/auth/password", fakeAuth, RateLimitByUserID(2, time.Minute, "slow down"), func(c fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	doReq := func(user string) int {
		req := httptest.NewRequest(http.MethodPut, "/auth/password", nil)
		req.Header.Set("X-Test-User", user)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	if got := doReq("alice"); got != http.StatusOK {
		t.Fatalf("alice #1: got %d, want 200", got)
	}
	if got := doReq("alice"); got != http.StatusOK {
		t.Fatalf("alice #2: got %d, want 200", got)
	}
	if got := doReq("alice"); got != http.StatusTooManyRequests {
		t.Fatalf("alice #3: got %d, want 429", got)
	}
	// Bob shares the exact same IP (office Wi-Fi) -> still allowed!
	if got := doReq("bob"); got != http.StatusOK {
		t.Fatalf("bob #1 on same IP: got %d, want 200", got)
	}
}

func TestRateLimitByJSONField_PerTargetAndComposite(t *testing.T) {
	app := fiber.New(FiberConfig(true, "CF-Connecting-IP", []string{"0.0.0.0/0"}))

	// 1. Per-email only (includeIP = false): blocks distributed botnet hammering one victim across IPs
	app.Post("/forgot", RateLimitByJSONField("email", false, 2, time.Minute, "email limit"), func(c fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	// 2. Composite IP + identifier (includeIP = true): coworkers on same IP don't block each other
	app.Post("/login", RateLimitByJSONField("identifier", true, 2, time.Minute, "login limit"), func(c fiber.Ctx) error {
		return c.SendStatus(http.StatusOK)
	})

	postJSON := func(path, cfIP, body string) int {
		req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("CF-Connecting-IP", cfIP)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("app.Test failed: %v", err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	// Distributed botnet targets victim@example.com from 3 different IPs (and mixed case!) -> 3rd blocked!
	if got := postJSON("/forgot", "203.0.113.1", `{"email":"Victim@Example.com"}`); got != http.StatusOK {
		t.Fatalf("forgot #1: got %d, want 200", got)
	}
	if got := postJSON("/forgot", "203.0.113.2", `{"email":"victim@example.com"}`); got != http.StatusOK {
		t.Fatalf("forgot #2: got %d, want 200", got)
	}
	if got := postJSON("/forgot", "203.0.113.3", `{"email":" victim@example.com "}`); got != http.StatusTooManyRequests {
		t.Fatalf("forgot #3 from 3rd IP: got %d, want 429", got)
	}

	// Composite /login: Alice fails twice on office IP -> 3rd blocked, but Bob on same IP succeeds!
	if got := postJSON("/login", "198.51.100.5", `{"identifier":"alice"}`); got != http.StatusOK {
		t.Fatalf("login alice #1: got %d, want 200", got)
	}
	if got := postJSON("/login", "198.51.100.5", `{"identifier":"ALICE"}`); got != http.StatusOK {
		t.Fatalf("login alice #2: got %d, want 200", got)
	}
	if got := postJSON("/login", "198.51.100.5", `{"identifier":"alice"}`); got != http.StatusTooManyRequests {
		t.Fatalf("login alice #3: got %d, want 429", got)
	}
	if got := postJSON("/login", "198.51.100.5", `{"identifier":"bob"}`); got != http.StatusOK {
		t.Fatalf("login bob on same office IP: got %d, want 200", got)
	}
}
