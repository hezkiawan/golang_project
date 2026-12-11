package catalog

import (
	"golang-microservice-practice/internal/middleware"

	"github.com/gofiber/fiber/v3"
)

func CatalogRoutes(app *fiber.App, handler *CatalogHandler, secret []byte) {
	auth := middleware.AuthMiddleware(secret)

	// anyone can see the list of services and refresh expired media URLs for active services
	app.Get("/services", handler.GetServices)
	app.Get("/services/:id/media/:mediaId/resolve", handler.ResolveServiceMedia)

	// only admins can create, edit, or soft-delete services and manage their media
	app.Post("/services", auth, middleware.AdminOnly(), handler.CreateService)
	app.Put("/services/:id", auth, middleware.AdminOnly(), handler.UpdateService)
	app.Delete("/services/:id", auth, middleware.AdminOnly(), handler.DeleteService)

	app.Post("/services/:id/media/upload-url", auth, middleware.AdminOnly(), handler.RequestMediaUploadURL)
	app.Post("/services/:id/media", auth, middleware.AdminOnly(), handler.AttachServiceMedia)
	app.Delete("/services/:id/media/:mediaId", auth, middleware.AdminOnly(), handler.DeleteServiceMedia)
}
