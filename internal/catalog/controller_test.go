package catalog

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
