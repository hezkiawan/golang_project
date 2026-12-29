package user

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang-microservice-practice/internal/payloadcrypto"
	"golang-microservice-practice/internal/storage"

	"firebase.google.com/go/v4/auth"
	"github.com/gofiber/fiber/v3"
	"github.com/golang-jwt/jwt/v5"
)

type UserHandler struct {
	Repo            *UserRepository
	JWTSecret       []byte
	FirebaseAuth    *auth.Client               // signs Firebase custom tokens
	JWKS            payloadcrypto.PublicKeySet // HPKE MLKEM1024-P384 public key for payload encryption
	ResetDispatcher *ResetDispatcher           // no more mailer or appbaseurl
	Store           storage.MediaStore
	MediaTTL        time.Duration
	MFAkey          []byte
}

// Filling u.AvatarURL and u.AvatarExpiresAt on GET /auth/me, PUT /auth/profile, and PUT /auth/avata
func (h *UserHandler) attachSignedAvatar(ctx context.Context, u *User) {
	// validation avatar object key not zero
	if u.AvatarObjectKey == "" || h.Store == nil {
		return
	}

	// create signed donwload url for the avatar
	signedURL, expiresAt, err := h.Store.SignDownloadURL(ctx, u.AvatarObjectKey, h.MediaTTL)
	if err != nil {
		log.Println("sign user avatar:", u.ID, err)
		return
	}
	u.AvatarURL = signedURL
	u.AvatarExpiresAt = &expiresAt
}

func validateUsername(username string) error {
	if n := utf8.RuneCountInString(username); n < 3 || n > 30 {
		return errors.New("username must be 3 - 30 characters")
	}

	if strings.Contains(username, "@") {
		return errors.New("username must not contain '@'")
	}

	if strings.ContainsAny(username, " \t\n\r") {
		return errors.New("username cannot contain spaces")
	}

	return nil
}

// RegisterUser godoc
// @Summary      Create an account
// @Description  Auth: public. Creates a normal user (role "user"). Does not log in: call POST /auth/login afterwards.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      RegisterRequest  true  "Email, username and password (8-72 characters)"
// @Success      201   {object}  User
// @Failure      400   {object}  ErrorResponse  "body can't be parsed, empty field, bad password length, or email already used"
// @Failure      500   {object}  ErrorResponse
// @Router       /auth/register [post]
func (h *UserHandler) RegisterUser(c fiber.Ctx) error {
	var body RegisterRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "cant parse body"})
	}

	email := strings.TrimSpace(body.Email)
	username := strings.TrimSpace(body.Username)

	// input validation
	if email == "" || !strings.Contains(email, "@") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "valid email is required"})
	}

	err := validateUsername(username)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "failed to create session"})
	}

	err = ValidatePassword(body.Password, username, email)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "failed to create session"})
	}

	hashedPassword, err := HashPassword(body.Password)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "password hashing error"})
	}

	// save the user
	u, err := h.Repo.CreateUser(c.Context(), username, email, hashedPassword)
	if err != nil {
		if errors.Is(err, ErrEmailTaken) || errors.Is(err, ErrUsernameTaken) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "database error"})
	}

	// issue session cookie right after registering
	err = h.issueSessionCookie(c, u.ID, u.Role)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to create session"})
	}

	return c.Status(fiber.StatusCreated).JSON(u)
}

func (h *UserHandler) issueSessionCookie(c fiber.Ctx, userID int64, role string) error {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"userId": userID,
		"role":   role,
		"exp":    time.Now().Add(24 * time.Hour).Unix(),
	})

	signedToken, err := token.SignedString(h.JWTSecret)
	if err != nil {
		return err
	}

	c.Cookie(&fiber.Cookie{
		Name:     "jwt",
		Value:    signedToken,
		Path:     "/",
		Expires:  time.Now().Add(24 * time.Hour),
		HTTPOnly: true,
	})

	return nil
}

// LoginUser godoc
// @Summary      Log in
// @Description  Auth: public. Checks email + password and sets the "jwt" HttpOnly cookie (valid 24 hours). The other services read that cookie.
// @Tags         auth
// @Accept       json
// @Produce      json
// @Param        body  body      LoginRequest  true  "Email and password"
// @Success      200   {object}  LoginResponse
// @Header       200   {string}  Set-Cookie  "jwt=<token>; Path=/; HttpOnly"
// @Failure      400   {object}  ErrorResponse  "body can't be parsed"
// @Failure      401   {object}  ErrorResponse  "wrong email or password"
// @Failure      500   {object}  ErrorResponse
// @Router       /auth/login [post]
func (h *UserHandler) LoginUser(c fiber.Ctx) error {
	var body LoginRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "can not parse request"})
	}

	identifier := strings.TrimSpace(body.Identifier)
	if identifier == "" || body.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "username/email and password are required"})
	}

	// get the user by email
	u, err := h.Repo.GetAuthByIdentifier(c.Context(), identifier)
	if errors.Is(err, ErrUserNotFound) {
		// same message as a wrong password: don't tell attackers which accounts exist
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "wrong username/email or password"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "database error"})
	}

	// check the password
	ok, needsRehash, err := VerifyPassword(u.PasswordHash, body.Password)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "password verification failed"})
	}
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "wrong username/email or password"})
	}
	// lazy password rehash if needed
	if needsRehash {
		newHash, err := HashPassword(body.Password)
		if err != nil {
			log.Println("password rehash failed")

		} else if err := h.Repo.UpdatePasswordHash(c.Context(), u.ID, newHash); err != nil {
			log.Println("password rehash update failed:", err)
		}
	}

	// Determine which MFA flow the user should enter.
	if u.MFAEnabled {
		status := "verify"
		purpose := mfaPurposeVerify
		// Create a short-lived MFA challenge token.
		challengeToken, err := SignMFAChallenge(h.JWTSecret, u.ID, purpose)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to create MFA challenge"})
		}
		// DO NOT issue the real session cookie yet.
		// The user is only fully authenticated after completing MFA.
		return c.Status(fiber.StatusOK).JSON(LoginResponse{
			Message:        "mfa required",
			MFARequired:    true,
			MFAStatus:      status,
			ChallengeToken: challengeToken,
		})
	}

	// issue session cookie if MFA is not enabled
	err = h.issueSessionCookie(c, u.ID, u.Role)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to create session"})
	}

	return c.Status(fiber.StatusOK).JSON(LoginResponse{
		Message: "login successful",
		Role:    u.Role,
	})

}

// LogoutUser godoc
// @Summary      Log out
// @Description  Auth: login required. Clears the "jwt" cookie.
// @Tags         auth
// @Produce      json
// @Success      200  {object}  MessageResponse
// @Failure      401  {object}  ErrorResponse  "not logged in"
// @Router       /auth/logout [post]
func (h *UserHandler) LogoutUser(c fiber.Ctx) error {
	// clear the cookie (Path must match the login cookie)
	c.Cookie(&fiber.Cookie{
		Name:     "jwt",
		Value:    "",
		Path:     "/",
		Expires:  time.Now().Add(-(24 * time.Hour)),
		HTTPOnly: true,
	})

	return c.JSON(MessageResponse{Message: "logged out successfully"})
}

// GetAllUsers godoc
// @Summary      List users (admin table)
// @Description  Auth: admin only. One page of users. All filters combine with AND. (Responses may be slowed down by SLOW_MS, to test loading states.)
// @Tags         users
// @Produce      json
// @Param        page      query  int     false  "Page number"               default(1)
// @Param        limit     query  int     false  "Rows per page (max 100)"   default(10)
// @Param        sort      query  string  false  "Sort column"     Enums(username, email, role, created_at)
// @Param        order     query  string  false  "Sort direction"  Enums(asc, desc)
// @Param        role      query  string  false  "Comma-separated roles (admin, user), e.g. admin,user"
// @Param        username  query  string  false  "Search in the username"
// @Param        email     query  string  false  "Search in the email"
// @Param        q         query  string  false  "Search in username or email"
// @Success      200  {object}  UserPage
// @Failure      401  {object}  ErrorResponse  "not logged in"
// @Failure      403  {object}  ErrorResponse  "not an admin"
// @Failure      500  {object}  ErrorResponse
// @Router       /users [get]
func (h *UserHandler) GetAllUsers(c fiber.Ctx) error {
	// pagination
	page, err := strconv.Atoi(c.Query("page", "1"))
	if err != nil || page < 1 {
		page = 1
	}
	limit, err := strconv.Atoi(c.Query("limit", "10"))
	if err != nil || limit < 1 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}

	// sorting: map whitelist
	sortColumns := map[string]string{
		"username":   "username",
		"email":      "email",
		"role":       "role",
		"created_at": "created_at",
	}
	sortCol, ok := sortColumns[c.Query("sort")]
	if !ok {
		sortCol = "id"
	}
	order := strings.ToLower(c.Query("order"))
	if order != "asc" && order != "desc" {
		order = "asc"
	}

	// role filter: ?role=admin or ?role=admin,user
	allowed := map[string]bool{"admin": true, "user": true}
	roles := []string{}
	for _, part := range strings.Split(c.Query("role"), ",") {
		part = strings.TrimSpace(part)
		if allowed[part] {
			roles = append(roles, part)
		}
	}

	list, total, err := h.Repo.GetUsersPage(c.Context(), UserFilter{
		Page:     page,
		Limit:    limit,
		Sort:     sortCol,
		Order:    order,
		Username: strings.TrimSpace(c.Query("username")),
		Email:    strings.TrimSpace(c.Query("email")),
		Query:    strings.TrimSpace(c.Query("q")),
		Roles:    roles,
	})
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "database error"})
	}

	return c.JSON(UserPage{Data: list, Total: total, Page: page, Limit: limit})
}

// GetAllUsername godoc
// @Summary      All users, short form (lookup list)
// @Description  Auth: admin only. Every user with id, username, email and role, not paginated. (Responses may be slowed down by SLOW_MS.)
// @Tags         users
// @Produce      json
// @Param        sort  query     string  false  "Order by username"  Enums(asc, desc)
// @Success      200   {array}   UserSummary
// @Failure      401   {object}  ErrorResponse  "not logged in"
// @Failure      403   {object}  ErrorResponse  "not an admin"
// @Failure      500   {object}  ErrorResponse
// @Router       /usernames [get]
func (h *UserHandler) GetAllUsername(c fiber.Ctx) error {
	// only "asc" or "desc" are allowed; anything else = default order
	sort := strings.ToLower(strings.TrimSpace(c.Query("sort")))
	if sort != "asc" && sort != "desc" {
		sort = ""
	}

	list, err := h.Repo.GetUserSummaries(c.Context(), sort)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "database error"})
	}

	return c.JSON(list)
}

// GetMe godoc
// @Summary      Who am I
// @Description  Auth: login required. The logged-in user's profile. A valid cookie for a deleted user also gives 401.
// @Tags         auth
// @Produce      json
// @Success      200  {object}  User
// @Failure      401  {object}  ErrorResponse  "not logged in, or user not found"
// @Failure      500  {object}  ErrorResponse
// @Router       /auth/me [get]
func (h *UserHandler) GetMe(c fiber.Ctx) error {
	// userId was put here by the auth middleware, from the jwt cookie
	userID := c.Locals("userId").(int64)

	u, err := h.Repo.GetByID(c.Context(), userID)
	if errors.Is(err, ErrUserNotFound) {
		// jwt is valid but the user was deleted -> treat as logged out
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user not found"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"message": "database error"})
	}

	h.attachSignedAvatar(c.Context(), &u)
	return c.JSON(u)
}

// GetFirebaseToken godoc
// @Summary      Firebase custom token
// @Description  Auth: login required. A Firebase custom token whose uid is our user id; the frontend passes it to signInWithCustomToken so it can read its notifications from Firestore.
// @Tags         auth
// @Produce      json
// @Success      200  {object}  FirebaseTokenResponse
// @Failure      401  {object}  ErrorResponse  "not logged in"
// @Failure      500  {object}  ErrorResponse  "could not create firebase token"
// @Router       /auth/firebase-token [get]
//
// The browser is logged in with our own JWT cookie, but Firestore only trusts Firebase Auth.
// So we "translate": make a Firebase custom token whose uid is our user id as a string.
// The frontend signs in with it, and the Firestore rules compare request.auth.uid with recipientId.
func (h *UserHandler) GetFirebaseToken(c fiber.Ctx) error {
	userID := c.Locals("userId").(int64)

	token, err := h.FirebaseAuth.CustomToken(c.Context(), strconv.FormatInt(userID, 10))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not create firebase token"})
	}

	return c.JSON(FirebaseTokenResponse{Token: token})
}

// GetJWKS godoc
// @Summary      Public key for payload encryption
// @Description  Public. The browser encrypts every API request to this key (JWE, RSA-OAEP-256 + A256GCM).
// @Tags         auth
// @Produce      json
// @Success      200
// @Router       /auth/jwks [get]
func (h *UserHandler) GetJWKS(c fiber.Ctx) error {
	// no-cache: the browser may keep it, but must check again before reusing it,
	// so a rotated key is picked up
	c.Set("Cache-Control", "no-cache")
	return c.JSON(h.JWKS)
}

// UPDATE PROFILE HANDLER
func (h *UserHandler) UpdateProfile(c fiber.Ctx) error {
	userID := c.Locals("userId").(int64)
	var body UpdateProfileRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "cant parse body"})
	}
	email := strings.TrimSpace(body.Email)
	username := strings.TrimSpace(body.Username)

	// validate email and username
	if email == "" || !strings.Contains(email, "@") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "valid email is required"})
	}
	err := validateUsername(username)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	// Load current auth info
	curr, err := h.Repo.GetAuthByID(c.Context(), userID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "invalid user"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	// Require MFA only if email is actually changing
	emailChanged := !strings.EqualFold(email, curr.Email)

	if curr.MFAEnabled && emailChanged {
		if strings.TrimSpace(body.MFACode) == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "MFA code is required"})
		}

		status, msg := h.verifyAndConsumeMFA(c.Context(), curr, body.MFACode)
		if status != 0 {
			return c.Status(status).JSON(fiber.Map{"error": msg})
		}
	}

	// update profile
	u, err := h.Repo.UpdateProfile(c.Context(), userID, username, email)
	if err != nil {
		if errors.Is(err, ErrEmailTaken) || errors.Is(err, ErrUsernameTaken) {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": err.Error()})
		}

		if errors.Is(err, ErrUserNotFound) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": err.Error()})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	h.attachSignedAvatar(c.Context(), &u)
	return c.JSON(u)
}

// CHANGE PASSWORD HANDLER
func (h *UserHandler) ChangePassword(c fiber.Ctx) error {
	userID := c.Locals("userId").(int64)

	var body ChangePasswordRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "cant parse body"})
	}

	// validate basic inputs before hitting the DB
	if body.CurrentPassword == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "current password is required"})
	}
	if body.CurrentPassword == body.NewPassword {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "new password must be different from current password"})
	}

	// get user auth from the db (needed for both current password check and zxcvbn userInputs)
	u, err := h.Repo.GetAuthByID(c.Context(), userID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user doesn't exist"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	if err := ValidatePassword(body.NewPassword, u.Username, u.Email); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	// verify current password with hash password from the repo
	ok, _, err := VerifyPassword(u.PasswordHash, body.CurrentPassword)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "password verification failed"})
	}
	if !ok {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "current password is incorrect"})
	}

	// MFA VERIFICATION IF ENABLED
	if u.MFAEnabled {
		if strings.TrimSpace(body.MFACode) == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "MFA verification code is required"})
		}

		if statusCode, errMessage := h.verifyAndConsumeMFA(c.Context(), u, body.MFACode); statusCode != 0 {
			return c.Status(statusCode).JSON(fiber.Map{
				"error": errMessage,
			})
		}
	}

	// hash password
	newHash, err := HashPassword(body.NewPassword)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "password hashing error"})

	}

	// update passowrd
	if err := h.Repo.UpdatePasswordHash(c.Context(), u.ID, newHash); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	return c.JSON(MessageResponse{Message: "password updated"})
}

// ---------- Reset Password ----------

const forgotPasswordSuccessMsg = "If an account with that email exists, a password reset link has been sent."

func (h *UserHandler) ForgotPassword(c fiber.Ctx) error {
	// parse body and validate email
	var body ForgotPasswordRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid"})
	}
	email := strings.TrimSpace(body.Email)

	if email == "" || !strings.Contains(email, "@") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "email is invalid"})
	}

	// call h.ResetDispatcher.Enqueue(email).
	// If it returns false (queue saturated), log a warning — still return 200 OK
	// with forgotPasswordSuccessMsg so we never leak internal state!
	if ok := h.ResetDispatcher.Enqueue(email); !ok {
		log.Println("queue is saturated!")
	}
	return c.JSON(MessageResponse{Message: forgotPasswordSuccessMsg})
}

func (h *UserHandler) ValidateResetToken(c fiber.Ctx) error {
	// when reset password page loads, this handler gets called to see if the reset token still valid
	// get the token from queyr param
	rawToken := strings.TrimSpace(c.Query("token"))
	if rawToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "no reset token"})
	}

	//hash raw token
	tokenHash := HashResetToken(rawToken)

	// check if that tokenHash from rawToken is valid
	_, err := h.Repo.GetUserByValidResetToken(c.Context(), tokenHash)
	if err != nil {
		if errors.Is(err, ErrInvalidResetToken) {
			// 400
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid token"})
		}

		// everything else
		// 500
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{"valid": true})
}

func (h *UserHandler) ResetPassword(c fiber.Ctx) error {
	// parse request body
	var body ResetPasswordRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid"})
	}

	// validate token exists
	rawToken := strings.TrimSpace(body.Token)
	if rawToken == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "token is required"})
	}

	// hash token
	tokenHash := HashResetToken(rawToken)

	// get user from hashed token / repo validates token
	u, err := h.Repo.GetUserByValidResetToken(c.Context(), tokenHash)
	if err != nil {
		if errors.Is(err, ErrInvalidResetToken) {
			// 400
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}

		// everything else
		// 500
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}

	// validate the new user password
	err = ValidatePassword(body.NewPassword, u.Username, u.Email)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	// hash user's new password
	newPasswordHash, err := HashPassword(body.NewPassword)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}

	// invalidate the reset token and update password / transaction
	err = h.Repo.ConsumeResetTokenAndUpdatePassword(c.Context(), tokenHash, newPasswordHash)
	if err != nil {
		if errors.Is(err, ErrInvalidResetToken) {
			// 400
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}

		// everything else
		// 500
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "internal server error"})
	}

	return c.JSON(MessageResponse{Message: "password has been reset"})
}

// ---------- Profile Picture (Avatar) ----------

// RequestAvatarUploadURL validates image type & size (<= 2 MB) and returns a 5-min V4 Signed PUT URL.
func (h *UserHandler) RequestAvatarUploadURL(c fiber.Ctx) error {
	userID := c.Locals("userId").(int64)

	var body AvatarUploadURLRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "cant parse body"})
	}

	ext, err := storage.ValidateAvatar(body.ContentType, body.SizeBytes)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}

	objectKey, err := storage.NewObjectKey(fmt.Sprintf("avatars/%d", userID), ext)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not generate object key"})
	}

	normalizedCT := strings.ToLower(strings.TrimSpace(body.ContentType))
	policy, err := h.Store.SignUploadPostPolicy(c.Context(), objectKey, normalizedCT, storage.MaxAvatarBytes, storage.UploadURLTTL)
	if err != nil {
		log.Println("sign avatar upload url:", err.Error())
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not generate upload url"})
	}

	return c.JSON(AvatarUploadURLResponse{
		ObjectKey: objectKey,
		UploadURL: policy.URL,
		Fields:    policy.Fields,
		ExpiresAt: policy.ExpiresAt,
	})
}

// UpdateAvatar saves the uploaded avatar object_key for the logged-in user and cleans up the previous object.
func (h *UserHandler) UpdateAvatar(c fiber.Ctx) error {
	// get user id from cookie
	userID := c.Locals("userId").(int64)

	// get the request body
	var body UpdateAvatarRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "cant parse body"})
	}

	// check new object key prefix & security check
	expectedPrefix := fmt.Sprintf("avatars/%d/", userID)
	if !strings.HasPrefix(body.ObjectKey, expectedPrefix) || strings.Contains(body.ObjectKey, "..") {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid avatar object_key"})
	}

	// Inspect real object in GCS
	info, err := h.Store.InspectObject(c.Context(), body.ObjectKey)
	if err != nil {
		if errors.Is(err, storage.ErrObjectNotFound) {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
		}

		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not verify upload file"})
	}

	// Validate REAL avatar bytes & size (JPEG/PNG/WebP <= 2 MB)
	if _, err := storage.ValidateAvatar(info.DetectedContentType, info.SizeBytes); err != nil {
		err = h.Store.DeleteObject(c.Context(), body.ObjectKey)
		if err != nil {
			log.Printf("failed to delete object %q: %v", body.ObjectKey, err.Error())
		}
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "uploaded file must be a valid JPEG, PNG, or WebP image (2 MB max)"})
	}

	// update avatar object key
	oldKey, u, err := h.Repo.UpdateAvatar(c.Context(), userID, body.ObjectKey)
	if errors.Is(err, ErrUserNotFound) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user not found"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	// delete avatar in GCS bucket
	if oldKey != "" && oldKey != body.ObjectKey {
		if err := h.Store.DeleteObject(c.Context(), oldKey); err != nil {
			log.Println("delete old avatar:", oldKey, err)
		}
	}

	// attached signed avatar
	h.attachSignedAvatar(c.Context(), &u)
	return c.JSON(u)
}

// ResolveAvatar re-signs the logged-in user's profile picture GET URL after it expires.
func (h *UserHandler) ResolveAvatar(c fiber.Ctx) error {
	userID := c.Locals("userId").(int64)

	u, err := h.Repo.GetByID(c.Context(), userID)
	if errors.Is(err, ErrUserNotFound) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user not found"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}
	if u.AvatarObjectKey == "" {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "no profile picture set"})
	}

	signedURL, expiresAt, err := h.Store.SignDownloadURL(c.Context(), u.AvatarObjectKey, h.MediaTTL)
	if err != nil {
		log.Println("resolve avatar:", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "could not sign avatar url"})
	}

	return c.JSON(ResolvedAvatarResponse{
		AvatarURL:       signedURL,
		AvatarExpiresAt: expiresAt,
	})
}

// give the frontend the QR code
func (h *UserHandler) SetupMFA(c fiber.Ctx) error {

	// 1. load the user
	userID := c.Locals("userId").(int64)
	u, err := h.Repo.GetAuthByID(c.Context(), userID)
	if errors.Is(err, ErrUserNotFound) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "invalid MFA session",
		})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "database error",
		})
	}

	// 2. check if already enabled
	if u.MFAEnabled {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"error": "MFA already enabled",
		})
	}

	// 3. Generate TOTP setup
	secret, qrDataURL, err := GenerateTOTPSetup(u.Email)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to generate MFA setup",
		})
	}

	// 4. Encrypt MFA secret
	enc, err := EncryptMFASecret(h.MFAkey, secret)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to encrypt MFA secret",
		})
	}

	// 5. save encrypted secret to database
	if err := h.Repo.SavePendingMFASecret(c.Context(), u.ID, enc); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to save MFA secret",
		})
	}

	// 6. return qrdataurl, secret, account name
	return c.Status(fiber.StatusOK).JSON(MFASetupResponse{
		QRDataURL:   qrDataURL,
		Secret:      secret,
		AccountName: u.Email,
	})
}

// did the user actually scan the QR code?
func (h *UserHandler) ConfirmMFASetup(c fiber.Ctx) error {
	var body MFAConfirmSetupRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "cannot parse request",
		})
	}

	// 2. load user
	userID := c.Locals("userId").(int64)
	u, err := h.Repo.GetAuthByID(c.Context(), userID)
	if errors.Is(err, ErrUserNotFound) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "invalid MFA session",
		})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "database error",
		})
	}

	// 3. make sure nfa is not enabled or secret is NOT empty
	if u.MFAEnabled || u.MFASecretEnc == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "MFA setup has not been initialized",
		})
	}

	// 4. decrtyp secret from db
	secret, err := DecryptMFASecret(h.MFAkey, u.MFASecretEnc)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to decrypt MFA secret",
		})
	}

	// 5. verify totp code
	ok, step, err := VerifyTOTPCodeStrict(secret, body.Code, time.Now())
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to verify MFA code",
		})
	}
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "invalid or expired verification code",
		})
	}

	// 6. enable MFA for the user
	if err := h.Repo.EnableMFA(c.Context(), u.ID, step); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to enable MFA",
		})
	}

	return c.Status(fiber.StatusOK).JSON(MessageResponse{
		Message: "MFA Enabled",
	})
}

// verify mfa for returning user
func (h *UserHandler) VerifyMFA(c fiber.Ctx) error {
	var body MFAVerifyRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"error": "cannot parse request",
		})
	}

	// 1. verify mfa challenge TOKEN is purpose verify
	userID, err := VerifyMFAChallenge(
		h.JWTSecret,
		body.ChallengeToken,
		mfaPurposeVerify,
	)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": err.Error(),
		})
	}

	// 2. load user
	u, err := h.Repo.GetAuthByID(c.Context(), userID)
	if errors.Is(err, ErrUserNotFound) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"error": "invalid MFA session",
		})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "database error",
		})
	}

	// verify and consume MFA otp code
	if statusCode, errMessage := h.verifyAndConsumeMFA(c.Context(), u, body.Code); statusCode != 0 {
		return c.Status(statusCode).JSON(fiber.Map{
			"error": errMessage,
		})
	}
	// 7. if success issue jwt session cookie
	if err := h.issueSessionCookie(c, u.ID, u.Role); err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"error": "failed to create session",
		})
	}

	return c.Status(fiber.StatusOK).JSON(LoginResponse{
		Message: "login successful",
		Role:    u.Role,
	})
}

// helper functin to VERIFY TOTP Code from user and SAVE the latest MFA time step to db
func (h *UserHandler) verifyAndConsumeMFA(ctx context.Context, u UserAuth, code string) (statusCode int, errMessage string) {
	// check if MFA is enabled
	if !u.MFAEnabled || u.MFASecretEnc == "" {
		return fiber.StatusBadRequest, "MFA is not enabled"
	}

	// decrypt MFA secret
	secret, err := DecryptMFASecret(h.MFAkey, u.MFASecretEnc)
	if err != nil {
		return fiber.StatusInternalServerError, "failed to decrypt MFA secret"
	}

	// verify totp code entered by user
	ok, step, err := VerifyTOTPCodeStrict(secret, code, time.Now())
	if err != nil {
		return fiber.StatusInternalServerError, "failed to verify OTP"
	}
	if !ok {
		return fiber.StatusUnauthorized, "invalid or expired OTP code"
	}

	//save the latest mfa time step to db
	if err := h.Repo.ConsumeMFATimeStep(ctx, u.ID, step); err != nil {
		if errors.Is(err, ErrMFACodeAlreadyUsed) {
			return fiber.StatusUnauthorized, err.Error()
		}

		return fiber.StatusInternalServerError, "database error"
	}

	return 0, ""
}

func (h *UserHandler) DisableMFA(c fiber.Ctx) error {
	// bind MFADisableRequest (password & otp code)
	var body MFADisableRequest
	if err := c.Bind().Body(&body); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "can not parse request"})
	}

	// password and otp can not be empty
	if body.CurrentPassword == "" || strings.TrimSpace(body.Code) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "current password and verification code are required"})
	}

	// get user ID from fiber locals
	userID := c.Locals("userId").(int64)

	// get user from DB
	u, err := h.Repo.GetAuthByID(c.Context(), userID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "user doesn't exist"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	if !u.MFAEnabled {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "MFA is not enabled"})
	}

	// check the password
	ok, _, err := VerifyPassword(u.PasswordHash, body.CurrentPassword)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "password verification failed"})
	}
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "current password is incorrect"})
	}

	// verify and consumeMFA
	if statusCode, errMessage := h.verifyAndConsumeMFA(c.Context(), u, body.Code); statusCode != 0 {
		return c.Status(statusCode).JSON(fiber.Map{
			"error": errMessage,
		})
	}

	// SET user's mfa to disable in db
	err = h.Repo.DisableMFA(c.Context(), u.ID)
	if err != nil {
		if errors.Is(err, ErrUserNotFound) {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "failed to disable MFA"})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "database error"})
	}

	return c.Status(fiber.StatusOK).JSON(MessageResponse{Message: "MFA disabled"})
}
