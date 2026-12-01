package middleware

import (
	"crypto/rsa"
	"errors"
	"strings"
	"time"

	"golang-microservice-practice/internal/payloadcrypto"

	"github.com/gofiber/fiber/v3"
)

// PayloadEncryption decrypts every request and encrypts every response.
// required = false lets plain requests through (for Swagger and debugging in development).
func PayloadEncryption(key *rsa.PrivateKey, kid string, required bool, guard *payloadcrypto.ReplayGuard) fiber.Handler {
	return func(c fiber.Ctx) error {
		// everything before c.Next() runs before the controller
		// everything after c.Next() runs after the controller

		// 1. SKIP PUBLIC ROUTE ->  Public routes that must work without an envelope.
		if c.Path() == "/auth/jwks" || strings.HasPrefix(c.Path(), "/swagger") {
			return c.Next()
		}

		// 2. Find the envelope: in the body for POST/PUT, in a header for GET/DELETE.
		var compact string
		if c.Get("Content-Type") == "application/jose" {
			compact = string(c.Body())
		} else {
			compact = c.Get("X-Enc-Envelope")
		}

		if compact == "" {
			if required {
				return badEnvelope(c)
			}
			return c.Next() // development only: a plain request
		}

		// 3. Decrypt and replay guard check it
		env, rk, err := payloadcrypto.DecryptEnvelope(compact, key, kid)
		if err != nil {
			return badEnvelope(c)
		}
		if err := guard.Check(env.IAT, env.JTI, time.Now()); err != nil {
			return badEnvelope(c)
		}

		// 4. Give the controller the plain JSON. Always replace the body, so plain bytes sent next to a header envelope are thrown away.
		// remove body
		c.Request().ResetBody()
		// restore body from envelope
		if len(env.Body) > 0 {
			c.Request().SetBody(env.Body)
			c.Request().Header.SetContentType("application/json")
		}
		
		// 5. Run the controller.
		if err := c.Next(); err != nil {
			// A returned error (for example 404 for an unknown route) would
			// otherwise be written by Fiber AFTER us, unencrypted. Write it now.
			code := fiber.StatusInternalServerError
			var fe *fiber.Error
			if errors.As(err, &fe) {
				code = fe.Code
			}
			_ = c.Status(code).JSON(fiber.Map{"error": "request failed"})
		}

		// 6. Encrypt whatever the controller wrote, with the browser's key.
		jwe, err := payloadcrypto.EncryptResponse(c.Response().Body(), rk)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal error"})
		}
		c.Response().SetBodyString(jwe)
		c.Set("Content-Type", "application/jose")

		return nil
	}
}

// badEnvelope is the one answer for every envelope problem.
// The same message every time, so an attacker can't learn which check failed.
func badEnvelope(c fiber.Ctx) error {
	return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
}
