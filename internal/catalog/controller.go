package catalog

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"

	"golang-microservice-practice/internal/storage"

	"github.com/gofiber/fiber/v3"
)

type CatalogHandler struct {
	Repo     *CatalogRepository
	Store    storage.MediaStore
	MediaTTL time.Duration
}

func validateServiceRequest(body ServiceRequest) error {
	if strings.TrimSpace(body.Name) == "" {
		return errors.New("name is required")
	}
	if len(strings.TrimSpace(body.Description)) > 1000 {
		return errors.New("description must be 1000 characters or fewer")
	}
	if body.Price < 0 {
		return errors.New("price cannot be negative")
	}
	if body.DurationMinutes <= 0 {
		return errors.New("duration_minutes must be greater than 0")
	}
	return nil
}

// attaach a fresh signed GET URL to a slice of ServiceMedia -> called by GetServices, UpdateServices
func (h *CatalogHandler) signMediaSlice(ctx context.Context, items []ServiceMedia) error {
	if h.Store == nil {
		return nil
	}
	for i := range items {
		signedURL, expiresAt, err := h.Store.SignDownloadURL(ctx, items[i].ObjectKey, h.MediaTTL)
		if err != nil {
			return err
		}
		items[i].URL = signedURL
		items[i].ExpiresAt = expiresAt
	}
	return nil
}

func (h *CatalogHandler) GetServices(c fiber.Ctx) error {
	list, err := h.Repo.GetServices(c.Context())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	for i := range list {
		if err := h.signMediaSlice(c.Context(), list[i].Media); err != nil {
			log.Println("sign service media:", err)
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not sign media urls"})
		}
	}

	return c.JSON(list)
}

func (h *CatalogHandler) CreateService(c fiber.Ctx) error {
	var body ServiceRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	// Sensible default if an older client omits duration_minutes
	if body.DurationMinutes == 0 {
		body.DurationMinutes = 60
	}
	if err := validateServiceRequest(body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	newService, err := h.Repo.CreateService(c.Context(), body.Name, body.Description, body.Price, body.DurationMinutes)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	return c.Status(fiber.StatusCreated).JSON(newService)
}

func (h *CatalogHandler) UpdateService(c fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid service id"})
	}

	var body ServiceRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}
	if body.DurationMinutes == 0 {
		body.DurationMinutes = 60
	}
	if err := validateServiceRequest(body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	updated, err := h.Repo.UpdateService(c.Context(), id, body.Name, body.Description, body.Price, body.DurationMinutes)
	if errors.Is(err, ErrServiceNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	if err := h.signMediaSlice(c.Context(), updated.Media); err != nil {
		log.Println("sign updated service media:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not sign media urls"})
	}

	return c.JSON(updated)
}

func (h *CatalogHandler) DeleteService(c fiber.Ctx) error {
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid service id"})
	}

	err = h.Repo.DeleteService(c.Context(), id)
	if errors.Is(err, ErrServiceNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// ---------- Service Media Endpoints ----------

// Step 1 of uploading — validates everything up front and hands the browser a temporary upload URL.
func (h *CatalogHandler) RequestMediaUploadURL(c fiber.Ctx) error {
	// get the servie id as int
	serviceID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid service id"})
	}

	// get the content type and size bytes of the requested media to upload
	var body MediaUploadURLRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	// call ValidaServiceMedia to get extension
	mediaType, ext, err := storage.ValidateServiceMedia(body.ContentType, body.SizeBytes)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	// check if the service is still active
	exists, err := h.Repo.ServiceExistsActive(c.Context(), serviceID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": ErrServiceNotFound.Error()})
	}

	// count how many media the service already have
	count, err := h.Repo.CountServiceMedia(c.Context(), serviceID)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}
	if count >= storage.MaxServiceMedia {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": ErrMediaLimitReached.Error()})
	}

	// create a new object key for the media
	objectKey, err := storage.NewObjectKey(fmt.Sprintf("services/%d", serviceID), ext)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not generate object key"})
	}

	// make all lowercase
	normalizedCT := strings.ToLower(strings.TrimSpace(body.ContentType))
	maxBytes := storage.MaxBytesForMediaType(mediaType)

	// create a signed upload url
	policy, err := h.Store.SignUploadPostPolicy(c.Context(), objectKey, normalizedCT, maxBytes, storage.UploadURLTTL)
	if err != nil {
		log.Println("sign upload url:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not generate upload url"})
	}

	// return response with objectkey, uploadurl, expires at
	return c.JSON(MediaUploadURLResponse{
		ObjectKey: objectKey,
		UploadURL: policy.URL,
		Fields:    policy.Fields,
		ExpiresAt: policy.ExpiresAt,
	})
}

// AttachServiceMedia saves the uploaded GCS object key in Postgres and returns a freshly signed item.
// Step 3 of uploading — confirms the file is in GCS, saves its metadata in Postgres, and returns the ready-to-render media item.
func (h *CatalogHandler) AttachServiceMedia(c fiber.Ctx) error {
	// get the service id in int
	serviceID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid service id"})
	}

	// get the object key, content type, and size to be saved to DB
	var body AttachMediaRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid request body"})
	}

	// security check the prefix is correct and against path traversal
	expectedPrefix := fmt.Sprintf("services/%d/", serviceID)
	if !strings.HasPrefix(body.ObjectKey, expectedPrefix) || strings.Contains(body.ObjectKey, "..") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid object_key for this service"})
	}

	// validate service media and get media type
	if _, _, err := storage.ValidateServiceMedia(body.ContentType, body.SizeBytes); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	normalizedCT := strings.ToLower(strings.TrimSpace(body.ContentType))

	// Inspect the real object in GCS
	info, err := h.Store.InspectObject(c.Context(), body.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}
		log.Println("inspect ", body.ObjectKey, err.Error())
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not verify uploaded file"})
	}

	// validate real bytes + real size from GCS
	realMediaType, _, err := storage.ValidateServiceMedia(info.DetectedContentType, info.SizeBytes)
	if err != nil || info.DetectedContentType != normalizedCT {
		// delete this now proven to be spoofed/oversized object from GCS (log any delete error)
		err = h.Store.DeleteObject(c.Context(), body.ObjectKey)
		if err != nil {
			log.Printf("failed to delete object %q: %v", body.ObjectKey, err.Error())
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "uploaded file content or size does not match allowed media rules"})
	}

	// add the new service media to DB
	m, err := h.Repo.AddServiceMedia(c.Context(), serviceID, body.ObjectKey, realMediaType, info.DetectedContentType, info.SizeBytes)
	if errors.Is(err, ErrServiceNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	}
	if errors.Is(err, ErrMediaLimitReached) {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	// create a download url
	signedURL, expiresAt, err := h.Store.SignDownloadURL(c.Context(), m.ObjectKey, h.MediaTTL)
	if err != nil {
		log.Println("sign attached media:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not sign media url"})
	}
	m.URL = signedURL
	m.ExpiresAt = expiresAt

	// return ServiceMedia
	return c.Status(fiber.StatusCreated).JSON(m)
}

// DeleteServiceMedia removes the DB row and deletes the object from private GCS.
func (h *CatalogHandler) DeleteServiceMedia(c fiber.Ctx) error {
	serviceID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid service id"})
	}
	mediaID, err := strconv.ParseInt(c.Params("mediaId"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid media id"})
	}

	objectKey, err := h.Repo.DeleteServiceMedia(c.Context(), serviceID, mediaID)
	if errors.Is(err, ErrMediaNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	if err := h.Store.DeleteObject(c.Context(), objectKey); err != nil {
		// DB row is already deleted; log GCS cleanup failure rather than failing the request.
		log.Println("delete gcs service media:", objectKey, err)
	}

	return c.SendStatus(fiber.StatusNoContent)
}

// Re-signing an expired image/video URL when the frontend gets a 403 or the user clicks Refresh.
func (h *CatalogHandler) ResolveServiceMedia(c fiber.Ctx) error {
	// get service id as int
	serviceID, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid service id"})
	}

	// get the media id from request
	mediaID, err := strconv.ParseInt(c.Params("mediaId"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid media id"})
	}

	// get service media by id from DB
	m, err := h.Repo.GetServiceMediaByID(c.Context(), serviceID, mediaID)
	if errors.Is(err, ErrMediaNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": err.Error()})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	// create a new signed download URL
	signedURL, expiresAt, err := h.Store.SignDownloadURL(c.Context(), m.ObjectKey, h.MediaTTL)
	if err != nil {
		log.Println("resolve service media:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not sign media url"})
	}

	// return resolve media response object
	return c.JSON(ResolvedMediaResponse{URL: signedURL, ExpiresAt: expiresAt})
}
