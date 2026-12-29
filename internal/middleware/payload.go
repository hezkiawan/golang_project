package middleware

import (
	"crypto/hpke"
	"errors"
	"strings"
	"time"

	"golang-microservice-practice/internal/payloadcrypto"

	"github.com/gofiber/fiber/v3"
)

// PayloadEncryption decrypts every request (HPKE MLKEM1024-P384) and encrypts every response (AES-256-GCM JWE).
// required = false lets plain requests through (for Swagger and debugging in development).
func PayloadEncryption(key hpke.PrivateKey, kid string, required bool, guard *payloadcrypto.ReplayGuard) fiber.Handler {
	return func(c fiber.Ctx) error {
		// Step 1: Skip public routes that must work before the browser has fetched the public key.
		if c.Path() == "/auth/jwks" || strings.HasPrefix(c.Path(), "/swagger") {
			return c.Next()
		}

		// Step 2: Locate the HPKE envelope:
		//   - POST/PUT/PATCH send it in the request body with Content-Type: application/hpke
		//   - GET/DELETE cannot have a body, so they send it in the X-Enc-Envelope header
		var compact string
		if strings.HasPrefix(c.Get("Content-Type"), "application/hpke") {
			compact = string(c.Body())
		} else {
			compact = c.Get("X-Enc-Envelope")
		}

		if compact == "" {
			if required {
				return badEnvelope(c)
			}
			return c.Next() // development only: allow plain JSON when ENC_REQUIRED=false
		}

		// Step 3: Decrypt with our MLKEM1024-P384 private key and verify replay protection (iat + jti).
		env, rk, err := payloadcrypto.DecryptEnvelope(compact, key, kid)
		if err != nil {
			return badEnvelope(c)
		}
		if err := guard.Check(env.IAT, env.JTI, time.Now()); err != nil {
			return badEnvelope(c)
		}

		// Step 4: Hand plain JSON to the downstream controller (controllers stay 100% unchanged!).
		// Always reset the body so any unencrypted bytes sent alongside a header envelope are discarded.
		c.Request().ResetBody()
		if len(env.Body) > 0 {
			c.Request().SetBody(env.Body)
			c.Request().Header.SetContentType("application/json")
		}

		// Step 5: Execute the actual route handler (controller).
		if err := c.Next(); err != nil {
			// Write any returned Fiber error now so it still gets encrypted below.
			code := fiber.StatusInternalServerError
			var fe *fiber.Error
			if errors.As(err, &fe) {
				code = fe.Code
			}
			_ = c.Status(code).JSON(fiber.Map{"error": "request failed"})
		}

		// Step 6: Encrypt the controller's JSON response with the browser's ephemeral 32-byte rk (AES-256-GCM JWE).
		jwe, err := payloadcrypto.EncryptResponse(c.Response().Body(), rk)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal error"})
		}
		c.Response().SetBodyString(jwe)
		c.Set("Content-Type", "application/jose")

		return nil
	}
}

// badEnvelope returns one uniform 400 error for every envelope failure so attackers cannot probe which check failed.
func badEnvelope(c fiber.Ctx) error {
	return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "bad request"})
}
