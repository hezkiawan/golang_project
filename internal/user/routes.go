package user

import (
	"golang-microservice-practice/internal/middleware"

	"github.com/gofiber/fiber/v3"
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

	// reset password
	auth.Post("/forgot-password", handler.ForgotPassword)
	auth.Get("/reset-password/validate", handler.ValidateResetToken)
	auth.Post("/reset-password", handler.ResetPassword)

	
	app.Get("/users", middleware.SlowDown(), authMiddleware, middleware.AdminOnly(), handler.GetAllUsers)
	app.Get("/usernames", middleware.SlowDown(), authMiddleware, middleware.AdminOnly(), handler.GetAllUsername)
}
