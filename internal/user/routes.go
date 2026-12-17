package user

import (
	"golang-microservice-practice/internal/middleware"

	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/limiter"
)

func UserRoutes(app *fiber.App, handler *UserHandler, authMiddleware fiber.Handler) {
	auth := app.Group("auth")
	auth.Post("/register", handler.RegisterUser)
	auth.Post("/login", handler.LoginUser)
	auth.Post("/logout", authMiddleware, handler.LogoutUser)
	auth.Get("/me", authMiddleware, handler.GetMe)
	auth.Get("/firebase-token", authMiddleware, handler.GetFirebaseToken) // for signInWithCustomToken in the frontend
	auth.Get("/jwks", handler.GetJWKS)                                    // public key for payload encryption, no login needed
	auth.Put("/profile", authMiddleware, handler.UpdateProfile)
	auth.Put("/password", authMiddleware, handler.ChangePassword)

	// profile picture (private GCS signed URLs)
	auth.Post("/avatar/upload-url", authMiddleware, handler.RequestAvatarUploadURL)
	auth.Put("/avatar", authMiddleware, handler.UpdateAvatar)
	auth.Get("/avatar/resolve", authMiddleware, handler.ResolveAvatar)

	// reset password
	forgotLimiter := limiter.New(limiter.Config{
		Max:               5,                //each ip max 5 requests
		Expiration:        15 * time.Minute, // keep counting request for 15 mins
		LimiterMiddleware: limiter.SlidingWindow{},
		LimitReached: func(c fiber.Ctx) error {
			// {"error": "too many password reset requests, please try again later"}
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "too many password reset requests, please try again later"})
		},
	})

	auth.Post("/forgot-password", forgotLimiter, handler.ForgotPassword)
	auth.Get("/reset-password/validate", handler.ValidateResetToken)
	auth.Post("/reset-password", handler.ResetPassword)

	app.Get("/users", middleware.SlowDown(), authMiddleware, middleware.AdminOnly(), handler.GetAllUsers)
	app.Get("/usernames", middleware.SlowDown(), authMiddleware, middleware.AdminOnly(), handler.GetAllUsername)

	// MFA routes
	mfaLimiter := limiter.New(limiter.Config{
		Max:        5,
		Expiration: 5 * time.Minute,
		LimitReached: func(c fiber.Ctx) error {
			// {"error": "too many password reset requests, please try again later"}
			return c.Status(fiber.StatusTooManyRequests).JSON(fiber.Map{"error": "too many log in requests, please try again later"})
		},
	})

	auth.Post("/mfa/setup", handler.SetupMFA)
	auth.Post("/mfa/confirm-setup", mfaLimiter, handler.ConfirmMFASetup)
	auth.Post("/mfa/verify", mfaLimiter, handler.VerifyMFA)
}
