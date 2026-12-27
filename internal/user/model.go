package user

import "time"

type User struct {
	ID              int64      `json:"user_id"`
	Username        string     `json:"username"`
	Email           string     `json:"email"`
	Role            string     `json:"role"`
	CreatedAt       time.Time  `json:"created_at"`
	MFAEnabled      bool       `json:"mfa_enabled"`
	AvatarObjectKey string     `json:"-"` // internal GCS key, never exposed directly
	AvatarURL       string     `json:"avatar_url,omitempty"`
	AvatarExpiresAt *time.Time `json:"avatar_expires_at,omitempty"`
}

// only used inside the user service for login. never sent as JSON: it holds the password hash
type UserAuth struct {
	ID           int64
	Username     string
	Email        string
	PasswordHash string
	Role         string
	CreatedAt    time.Time
	MFAEnabled   bool
	MFASecretEnc string
}

// POST /auth/register body
type RegisterRequest struct {
	Email    string `json:"email"`
	Username string `json:"username"`
	Password string `json:"password"` // 15-128 characters
}

// POST /auth/login body
type LoginRequest struct {
	Identifier string `json:"identifier"`
	Password   string `json:"password"`
}

// POST /auth/login answer: sets jwt cookie directly when MFA is off, or returns a short-lived mfa_verify challenge when MFA is enabled.
type LoginResponse struct {
	Message        string `json:"message"`
	Role           string `json:"role,omitempty"`
	MFARequired    bool   `json:"mfa_required,omitempty"`
	MFAStatus      string `json:"mfa_status,omitempty"` // "verify" when MFA is enabled
	ChallengeToken string `json:"challenge_token,omitempty"`
}

// GET /auth/firebase-token answer
type FirebaseTokenResponse struct {
	Token string `json:"token"`
}

// a simple {"message": "..."} answer, e.g. after logout
type MessageResponse struct {
	Message string `json:"message"`
}

// GET /users: one page of the admin users table
type UserPage struct {
	Data  []User `json:"data"`
	Total int    `json:"total"`
	Page  int    `json:"page"`
	Limit int    `json:"limit"`
}

// error body returned by the handlers. Most errors use "error"; some 500s use "message"
type ErrorResponse struct {
	Error   string `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
}

// one row of GET /usernames (the lookup list)
type UserSummary struct {
	ID       int64  `json:"user_id"`
	Username string `json:"username"`
	Email    string `json:"email"`
	Role     string `json:"role"`
}

// PUT /auth/profile body (mfa_code required only when MFA is enabled AND email changes)
type UpdateProfileRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	MFACode  string `json:"mfa_code,omitempty"`
}

// PUT /auth/password body (mfa_code required when MFA is enabled)
type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
	MFACode         string `json:"mfa_code,omitempty"`
}

// POST /auth/forgot-password body
type ForgotPasswordRequest struct {
	Email string `json:"email"`
}

// POST /auth/reset-password body
type ResetPasswordRequest struct {
	Token       string `json:"token"`
	NewPassword string `json:"new_password"`
}

// POST /auth/avatar/upload-url body
type AvatarUploadURLRequest struct {
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

// POST /auth/avatar/upload-url answer
type AvatarUploadURLResponse struct {
	ObjectKey string            `json:"object_key"`
	UploadURL string            `json:"upload_url"`
	Fields    map[string]string `json:"fields"`
	ExpiresAt time.Time         `json:"expires_at"`
}

// PUT /auth/avatar body (confirms a completed browser POST to GCS)
type UpdateAvatarRequest struct {
	ObjectKey string `json:"object_key"`
}

// GET /auth/avatar/resolve answer
type ResolvedAvatarResponse struct {
	AvatarURL       string    `json:"avatar_url"`
	AvatarExpiresAt time.Time `json:"avatar_expires_at"`
}

// POST /auth/mfa/setup answer (authenticated via jwt cookie)
type MFASetupResponse struct {
	QRDataURL   string `json:"qr_data_url"`
	Secret      string `json:"secret"`
	AccountName string `json:"account_name"`
}

// POST /auth/mfa/confirm-setup body (authenticated via jwt cookie)
type MFAConfirmSetupRequest struct {
	Code string `json:"code"`
}

// POST /auth/mfa/disable body (authenticated via jwt cookie; requires password + current TOTP)
type MFADisableRequest struct {
	CurrentPassword string `json:"current_password"`
	Code            string `json:"code"`
}

// POST /auth/mfa/verify body (pre-login; uses short-lived challenge_token)
type MFAVerifyRequest struct {
	ChallengeToken string `json:"challenge_token"`
	Code           string `json:"code"`
}
