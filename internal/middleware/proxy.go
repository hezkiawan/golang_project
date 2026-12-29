package middleware

import (
	"os"
	"strings"

	"github.com/gofiber/fiber/v3"
)

// Urutannya FiberConfigFromEnv baca config attributes dari env dulu baru main akan  call FiberConfig() to build a new fiber config from the .env

// FiberConfig builds a Fiber Config with safe reverse-proxy IP extraction.
// When trustProxy is true:
//   - If trustedProxies is non-empty, ONLY those IPs/CIDRs are trusted (e.g. Cloudflare ranges).
//   - If trustedProxies is empty, ONLY loopback (127.0.0.1 / ::1) is trusted (safe local dev behind Next.js).
func FiberConfig(trustProxy bool, proxyHeader string, trustedProxies []string) fiber.Config {
	// Post-quantum MLKEM1024-P384 puts a ~2.9 KB X-Enc-Envelope header on GET requests.
	// Fiber's default ReadBufferSize is 4 KB, which can overflow once cookies + headers are added.
	// Raise ReadBufferSize to 16 KB across all services so PQ headers never hit 431.
	cfg := fiber.Config{
		ReadBufferSize: 16 * 1024,
	}
	if !trustProxy {
		return cfg
	}

	// if header empty we give it the x-forwarded-for header, karena header ini universal
	header := strings.TrimSpace(proxyHeader)
	if header == "" {
		header = fiber.HeaderXForwardedFor
	}

	trustCfg := fiber.TrustProxyConfig{}
	if len(trustedProxies) > 0 {
		trustCfg.Proxies = trustedProxies
	} else {
		// if trust proxies list empty trust loopback -> means local development -> trust ip only for loopback
		trustCfg.Loopback = true
	}

	cfg.TrustProxy = true
	cfg.ProxyHeader = header
	cfg.TrustProxyConfig = trustCfg

	// making sure the ip address in the header is an actual ip address
	cfg.EnableIPValidation = true

	return cfg
}

// FiberConfigFromEnv reads TRUST_PROXY, PROXY_HEADER, and TRUSTED_PROXIES from .env.
func FiberConfigFromEnv() fiber.Config {
	// make sure TRUST_PROXY value is only "true" or "false"
	trustProxy := strings.ToLower(strings.TrimSpace(os.Getenv("TRUST_PROXY"))) != "false"
	proxyHeader := strings.TrimSpace(os.Getenv("PROXY_HEADER"))

	var proxies []string
	// get one long string separated by commans e.g. "173.245.48.0/20, 103.21.244.0/22"
	raw := os.Getenv("TRUSTED_PROXIES")

	// split returns array of strings from raw e.g []string{ "173.245.48.0/20",""}
	for _, p := range strings.Split(raw, ",") {
		p = strings.TrimSpace(p)
		// if empty dont append to proxies slice
		if p == "" {
			continue
		}
		proxies = append(proxies, p)
	}

	return FiberConfig(trustProxy, proxyHeader, proxies)
}
