package user

import (
	"encoding/json"
	"fmt"
	"time"

	"golang-microservice-practice/internal/middleware"

	"github.com/gofiber/fiber/v3"
)

func UserRoutes(app *fiber.App, handler *UserHandler, authMiddleware fiber.Handler) {
	auth := app.Group("auth")

	// Login: broad per-IP + NAT-safe composite IP:identifier (coworkers on shared Wi-Fi don't collide)
	loginIPLimiter := middleware.RateLimitByIP(20, 5*time.Minute, "too many login attempts, please try again later")
	loginAccountLimiter := middleware.RateLimitByJSONField("identifier", true, 5, 5*time.Minute, "too many login attempts for this account, please try again later")

	// Forgot password: per-IP + DB-free per-email (stops distributed multi-IP inbox bombing)
	forgotIPLimiter := middleware.RateLimitByIP(5, 15*time.Minute, "too many password reset requests, please try again later")
	forgotEmailLimiter := middleware.RateLimitByJSONField("email", false, 3, 15*time.Minute, "too many password reset requests for this email, please try again later")

	// Change password & profile update (authenticated): keyed by JWT userId (must mount AFTER authMiddleware)
	passwordUserLimiter := middleware.RateLimitByUserID(5, 15*time.Minute, "too many password change attempts, please try again later")
	profileUserLimiter := middleware.RateLimitByUserID(10, 15*time.Minute, "too many profile update attempts, please try again later")

	// MFA management (authenticated): keyed by JWT userId (must mount AFTER authMiddleware)
	mfaSetupUserLimiter := middleware.RateLimitByUserID(10, 5*time.Minute, "too many MFA setup requests, please try again later")
	mfaConfirmUserLimiter := middleware.RateLimitByUserID(5, 5*time.Minute, "too many verification attempts, please try again later")

	// MFA verify (pre-login): broad per-IP + per-verified-challenge userId (stops multi-IP OTP brute force)
	mfaIPLimiter := middleware.RateLimitByIP(20, 5*time.Minute, "too many verification attempts, please try again later")
	mfaUserLimiter := func(expectedPurpose string) fiber.Handler {
		return middleware.RateLimitCustom(5, 5*time.Minute, "too many verification attempts, please try again later", func(c fiber.Ctx) string {
			var body MFAVerifyRequest
			if err := json.Unmarshal(c.Body(), &body); err == nil {
				if uid, err := VerifyMFAChallenge(handler.JWTSecret, body.ChallengeToken, expectedPurpose); err == nil {
					return fmt.Sprintf("mfa:uid:%d", uid)
				}
			}
			return fmt.Sprintf("%s:ip:%s", c.Path(), c.IP())
		})
	}

	auth.Post("/register", handler.RegisterUser)
	auth.Post("/login", loginIPLimiter, loginAccountLimiter, handler.LoginUser)
	auth.Post("/logout", authMiddleware, handler.LogoutUser)
	auth.Get("/me", authMiddleware, handler.GetMe)
	auth.Get("/firebase-token", authMiddleware, handler.GetFirebaseToken) // for signInWithCustomToken in the frontend
	auth.Get("/jwks", handler.GetJWKS)                                    // public key for payload encryption, no login needed
	auth.Put("/profile", authMiddleware, profileUserLimiter, handler.UpdateProfile)
	auth.Put("/password", authMiddleware, passwordUserLimiter, handler.ChangePassword)

	// profile picture (private GCS signed URLs)
	auth.Post("/avatar/upload-url", authMiddleware, handler.RequestAvatarUploadURL)
	auth.Put("/avatar", authMiddleware, handler.UpdateAvatar)
	auth.Get("/avatar/resolve", authMiddleware, handler.ResolveAvatar)

	// reset password
	auth.Post("/forgot-password", forgotIPLimiter, forgotEmailLimiter, handler.ForgotPassword)
	auth.Get("/reset-password/validate", handler.ValidateResetToken)
	auth.Post("/reset-password", handler.ResetPassword)

	// MFA routes
	auth.Post("/mfa/setup", authMiddleware, mfaSetupUserLimiter, handler.SetupMFA)
	auth.Post("/mfa/confirm-setup", authMiddleware, mfaConfirmUserLimiter, handler.ConfirmMFASetup)
	auth.Post("/mfa/disable", authMiddleware, mfaConfirmUserLimiter, handler.DisableMFA)
	auth.Post("/mfa/verify", mfaIPLimiter, mfaUserLimiter(mfaPurposeVerify), handler.VerifyMFA)

	app.Get("/users", middleware.SlowDown(), authMiddleware, middleware.AdminOnly(), handler.GetAllUsers)
	app.Get("/usernames", middleware.SlowDown(), authMiddleware, middleware.AdminOnly(), handler.GetAllUsername)
}
