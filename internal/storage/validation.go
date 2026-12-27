package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/gabriel-vasile/mimetype"
)

const (
	BytesPerMB               = 1024 * 1024
	MaxImageBytes      int64 = 5 * 1024 * 1024  // 5 MB
	MaxVideoBytes      int64 = 25 * 1024 * 1024 // 25 MB
	MaxAvatarBytes     int64 = 2 * 1024 * 1024  // 2 MB
	InspectHeaderBytes int64 = 3072
)

var allowedImageExt = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

var allowedVideoExt = map[string]string{
	"video/mp4":  ".mp4",
	"video/webm": ".webm",
}

// We validate the file that user uploads here and create new object key for them

// ValidateServiceMedia checks contentType and sizeBytes for service uploads, is the media allowed?
// Returns mediaType ("image" or "video") and file extension (".jpg", ".mp4", ...).
func ValidateServiceMedia(contentType string, sizeBytes int64) (mediaType string, ext string, err error) {
	// normalize the MIME type so comparisons are case-insensitive.
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if sizeBytes <= 0 {
		return "", "", errors.New("file size must be greater than 0")
	}

	// validate if image
	if ext, ok := allowedImageExt[ct]; ok {
		if sizeBytes > MaxImageBytes {
			return "", "", fmt.Errorf("image must be %d mb or smaller", MaxImageBytes/BytesPerMB)
		}
		return "image", ext, nil
	}

	// validate if video
	if ext, ok := allowedVideoExt[ct]; ok {
		if sizeBytes > MaxVideoBytes {
			return "", "", fmt.Errorf("video must be %d mb or smaller", MaxVideoBytes/BytesPerMB)
		}
		return "video", ext, nil
	}

	return "", "", errors.New("unsupported file type; use JPEG, PNG, WebP, MP4, or WebM")
}

func MaxBytesForMediaType(mediaType string) int64 {
	switch mediaType {
	case "image":
		return MaxImageBytes
	case "video":
		return MaxVideoBytes
	default:
		return 0
	}
}

// DetectMediaContentType inspects <=512 header bytes to detect real MIME type,
// extending http.DetectContentType for standard MP4 (ftypisom/iso2/mp41/mp42) and 12-byte WebP headers.
func DetectMediaContentType(head []byte) string {
	return mimetype.Detect(head).String()
}

// ValidateAvatar checks contentType and sizeBytes for user profile pictures (images only, <= 2 MB).
func ValidateAvatar(contentType string, sizeBytes int64) (ext string, err error) {
	// normalize MIME type to be case insensitive
	ct := strings.ToLower(strings.TrimSpace(contentType))
	if sizeBytes <= 0 {
		return "", errors.New("file size must be greater than 0")
	}

	if ext, ok := allowedImageExt[ct]; ok {
		if sizeBytes > MaxAvatarBytes {
			return "", fmt.Errorf("image must be %d mb or smaller", MaxAvatarBytes/BytesPerMB)
		}
		return ext, nil
	}

	return "", errors.New("unsupported file type; use JPEG, PNG, or, WebP")

}

// create a safe object name
// builds a safe, non colliding, unguessable bucket path like "services/4/a1b2c3...jpg".
func NewObjectKey(prefix string, ext string) (string, error) {
	// generate 16 random bytes
	randomByte := make([]byte, 16)
	_, err := rand.Read(randomByte)
	if err != nil {
		return "", err
	}

	// turn random bytes to hex string
	hexName := hex.EncodeToString(randomByte)

	return fmt.Sprintf("%s/%s%s", strings.Trim(prefix, "/"), hexName, ext), nil

}
