package middleware

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

// Different ways of generating keys
// e.g Key: /auth/login:ip:1.2.3.4 -> 5 requests, or /auth/password:uid:42 -> 2 requests, etc

// foundation for every rate limiter, other function calls this with different key func
func RateLimitCustom(max int, window time.Duration, message string, keyFn func(fiber.Ctx) string) fiber.Handler {
	// default message if empty
	if message == "" {
		message = "too many requests, please try again later"
	}

	return limiter.New(limiter.Config{
		Max:               max,
		Expiration:        window,
		LimiterMiddleware: limiter.SlidingWindow{}, // udah fix sliding window disini
		KeyGenerator:      keyFn,
		LimitReached: func(c fiber.Ctx) error {
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{
				"error": message,
			})
		},
	})

}

// RateLimitByIP limits requests per real client IP (respecting Fiber TrustProxy config).
func RateLimitByIP(max int, window time.Duration, message string) fiber.Handler {
	return RateLimitCustom(max, window, message, func(c fiber.Ctx) string {
		// jadi key untuk bucket rate limitnya formatnya "path":ip:"ip_value" e.g /auth/login:ip:1.2.3.4
		return fmt.Sprintf("%s:ip:%s", c.Path(), c.IP())
	})
}

// RateLimitByUserID limits authenticated requests per JWT userId.
// IMPORTANT: Must be mounted AFTER AuthMiddleware so c.Locals("userId") is set!
func RateLimitByUserID(max int, window time.Duration, message string) fiber.Handler {
	return RateLimitCustom(max, window, message, func(c fiber.Ctx) string {
		// Read uid from fiber context locals (JWT udah di unload dari cookie ke c.locals ya)
		uid, ok := c.Locals("userId").(int64)
		if ok && uid > 0 {
			return fmt.Sprintf("%s:uid:%d", c.Path(), uid)
		}

		// fallback to return path and ip like rate limit by ip
		return fmt.Sprintf("%s:ip:%s", c.Path(), c.IP())
	})
}

// RateLimitByJSONField limits requests field inside the (already decrypted!) JSON request body, e.g. "email" or "identifier".
//   - includeIP == false: per-target bucket (e.g. per-email on /forgot-password to stop multi-IP bombing)
//   - includeIP == true:  composite IP + target bucket (e.g. IP+identifier on /login so NAT coworkers don't collide)
func RateLimitByJSONField(field string, includeIP bool, max int, window time.Duration, message string) fiber.Handler {
	return RateLimitCustom(max, window, message, func(c fiber.Ctx) string {
		var payload map[string]any
		if err := json.Unmarshal(c.Body(), &payload); err == nil {
			// get the field
			raw, ok := payload[field].(string)
			normalized := strings.ToLower(strings.TrimSpace(raw))

			if ok && normalized != "" {
				if includeIP {
					// kalau include ip bikin key nya composite
					return fmt.Sprintf("%s:ip:%s:%s:%s", c.Path(), c.IP(), field, normalized)
				}
				// kalau ga include ip ga pakai ip
				return fmt.Sprintf("%s:%s:%s", c.Path(), field, normalized)
			}
		}

		// fallback seperti ratelimit by ip
		return fmt.Sprintf("%s:ip:%s", c.Path(), c.IP())
	})
}
