package catalog

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang-microservice-practice/internal/storage"

	"github.com/gofiber/fiber/v3"
)

func TestValidateServiceRequest(t *testing.T) {

	tests := []struct {
		name    string
		req     ServiceRequest
		wantErr bool
	}{
		{
			name: "valid service",
			req: ServiceRequest{
				Name:            "Haircut",
				Description:     "Basic haircut",
				Price:           150000,
				DurationMinutes: 60,
			},
			wantErr: false,
		},

		{
			name: "blank name",
			req: ServiceRequest{
				Name:            "   ",
				Description:     "desc",
				Price:           150000,
				DurationMinutes: 60,
			},
			wantErr: true,
		},

		{
			name: "negative price",
			req: ServiceRequest{
				Name:            "Haircut",
				Description:     "desc",
				Price:           -1,
				DurationMinutes: 60,
			},
			wantErr: true,
		},

		{
			name: "zero duration",
			req: ServiceRequest{
				Name:            "Haircut",
				Description:     "desc",
				Price:           1000,
				DurationMinutes: 0,
			},
			wantErr: true,
		},

		{
			name: "description too long",
			req: ServiceRequest{
				Name:            "Haircut",
				Description:     strings.Repeat("a", 1001),
				Price:           1000,
				DurationMinutes: 60,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := validateServiceRequest(tt.req)

			if tt.wantErr && err == nil {
				t.Fatal("expected an error but got nil")
			}

			if !tt.wantErr && err != nil {
				t.Fatalf("expected no error but got %v", err)
			}
		})
	}
}

func TestAttachServiceMediaSecurityGuards(t *testing.T) {
	// Create a tiny Fiber app just for this test
	app := fiber.New()

	// Handler with nil Repo/Store.
	// Safe because every test case should return 400 BEFORE using them.
	h := &CatalogHandler{}

	// Register the route we want to test
	app.Post("/services/:id/media", h.AttachServiceMedia)

	tests := []struct {
		name string
		body string
	}{
		{
			name: "wrong service prefix",
			body: `{
				"object_key":"services/99/abc.jpg",
				"content_type":"image/jpeg",
				"size_bytes":1024
			}`,
		},
		{
			name: "path traversal",
			body: `{
				"object_key":"services/4/../avatars/1/secret.jpg",
				"content_type":"image/jpeg",
				"size_bytes":1024
			}`,
		},
		{
			name: "disallowed mime type",
			body: `{
				"object_key":"services/4/abc.pdf",
				"content_type":"application/pdf",
				"size_bytes":1024
			}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			// Build a fake HTTP request
			req := httptest.NewRequest(
				http.MethodPost,
				"/services/4/media",
				strings.NewReader(tt.body),
			)

			// Tell Fiber this is JSON
			req.Header.Set("Content-Type", "application/json")

			// Send the request through Fiber
			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() returned error: %v", err)
			}

			defer resp.Body.Close()
			
			// Every malicious request should be rejected
			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("expected status %d, got %d",
					http.StatusBadRequest,
					resp.StatusCode,
				)
			}
		})
	}
}

type fakeMediaStore struct {
	inspectInfo storage.ObjectInfo
	inspectErr  error
	deletedKeys []string
}

func (f *fakeMediaStore) SignUploadPostPolicy(ctx context.Context, objectKey, contentType string, maxBytes int64, ttl time.Duration) (storage.UploadPostPolicy, error) {
	return storage.UploadPostPolicy{}, nil
}
func (f *fakeMediaStore) SignDownloadURL(ctx context.Context, objectKey string, ttl time.Duration) (string, time.Time, error) {
	return "", time.Time{}, nil
}
func (f *fakeMediaStore) InspectObject(ctx context.Context, objectKey string) (storage.ObjectInfo, error) {
	return f.inspectInfo, f.inspectErr
}
func (f *fakeMediaStore) DeleteObject(ctx context.Context, objectKey string) error {
	f.deletedKeys = append(f.deletedKeys, objectKey)
	return nil
}
func (f *fakeMediaStore) Close() error { return nil }

func TestAttachServiceMediaInspectGuards(t *testing.T) {
	cases := []struct {
		name       string
		store      *fakeMediaStore
		wantDelete bool
	}{
		{
			name:       "missing object in GCS",
			store:      &fakeMediaStore{inspectErr: storage.ErrObjectNotFound},
			wantDelete: false,
		},
		{
			name: "spoofed PDF uploaded as JPEG",
			store: &fakeMediaStore{
				inspectInfo: storage.ObjectInfo{SizeBytes: 1024, DetectedContentType: "application/pdf"},
			},
			wantDelete: true,
		},
		{
			name: "mismatched valid MIME (PNG bytes claimed as JPEG)",
			store: &fakeMediaStore{
				inspectInfo: storage.ObjectInfo{SizeBytes: 1024, DetectedContentType: "image/png"},
			},
			wantDelete: true,
		},
		{
			name: "oversized real file in GCS",
			store: &fakeMediaStore{
				inspectInfo: storage.ObjectInfo{SizeBytes: storage.MaxImageBytes + 1, DetectedContentType: "image/jpeg"},
			},
			wantDelete: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app := fiber.New()
			h := &CatalogHandler{Store: tc.store}
			app.Post("/services/:id/media", h.AttachServiceMedia)

			req := httptest.NewRequest(
				http.MethodPost,
				"/services/4/media",
				strings.NewReader(`{"object_key":"services/4/abc.jpg","content_type":"image/jpeg","size_bytes":1024}`),
			)
			req.Header.Set("Content-Type", "application/json")

			resp, err := app.Test(req)
			if err != nil {
				t.Fatalf("app.Test() error: %v", err)
			}
			defer resp.Body.Close()

			if resp.StatusCode != http.StatusBadRequest {
				t.Fatalf("got status %d, want %d", resp.StatusCode, http.StatusBadRequest)
			}
			gotDeleted := len(tc.store.deletedKeys) == 1 && tc.store.deletedKeys[0] == "services/4/abc.jpg"
			if gotDeleted != tc.wantDelete {
				t.Fatalf("deletedKeys=%v, wantDelete=%v", tc.store.deletedKeys, tc.wantDelete)
			}
		})
	}
}
