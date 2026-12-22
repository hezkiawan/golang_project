package user

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// our own error, so the handler can say 401/404 without knowing about pgx
var ErrUserNotFound = errors.New("user not found")
var ErrEmailTaken = errors.New("email is already taken")
var ErrUsernameTaken = errors.New("username is already taken")
var ErrInvalidResetToken = errors.New("reset link is invalid or has expired")
var ErrMFACodeAlreadyUsed = errors.New("verification code already used; wait for the next code")

type UserRepository struct {
	DB *pgxpool.Pool
}

func NewUserRepository(db *pgxpool.Pool) *UserRepository {
	return &UserRepository{
		DB: db,
	}
}

// what the admin users table asks for (already validated by the handler)
type UserFilter struct {
	Page     int
	Limit    int
	Sort     string   // a whitelisted column
	Order    string   // "asc" or "desc"
	Username string   // search in username ("" = no search)
	Email    string   // search in email
	Query    string   // global search: username OR email
	Roles    []string // whitelisted roles, empty = all
}

// --------- Helper Function --------
func mapUniqueViolation(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		// ini index bawaan di postgres
		//   "users_email_key"    -> return ErrEmailTaken
		//   "users_username_key" -> return ErrUsernameTaken
		switch pgErr.ConstraintName {
		case "users_email_key":
			return ErrEmailTaken

		case "users_username_key":
			return ErrUsernameTaken
		}
	}
	return err
}

func (r *UserRepository) UpdatePasswordHash(ctx context.Context, userID int64, newHash string) error {
	_, err := r.DB.Exec(ctx, "UPDATE users SET password_hash = $1 WHERE id = $2", newHash, userID)

	return err
}

// ---------- register ----------

func (r *UserRepository) CreateUser(ctx context.Context, username string, email string, passwordHash string) (User, error) {
	var u User
	err := r.DB.QueryRow(ctx,
		"INSERT INTO users (username, email, password_hash) VALUES ($1, $2, $3) RETURNING id, username, email, role, created_at",
		username, email, passwordHash,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt)
	return u, mapUniqueViolation(err)
}

// ---------- login / me ----------

func (r *UserRepository) GetAuthByIdentifier(ctx context.Context, identifier string) (UserAuth, error) {
	var u UserAuth
	err := r.DB.QueryRow(ctx,
		"SELECT id, username, email, password_hash, role, created_at, mfa_enabled FROM users WHERE email = $1 OR username = $1",
		identifier,
	).Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.MFAEnabled)

	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrUserNotFound
	}
	return u, err
}

func (r *UserRepository) GetByID(ctx context.Context, id int64) (User, error) {
	var u User
	err := r.DB.QueryRow(ctx,
		"SELECT id, username, email, role, created_at, COALESCE(avatar_object_key, ''), mfa_enabled FROM users WHERE id = $1",
		id,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt, &u.AvatarObjectKey, &u.MFAEnabled)

	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrUserNotFound
	}
	return u, err
}

//ADMIN TABLE

// one page of users + the total that match the filter
func (r *UserRepository) GetUsersPage(ctx context.Context, f UserFilter) ([]User, int, error) {
	conditions := []string{}
	args := []any{}

	if f.Username != "" {
		args = append(args, "%"+f.Username+"%")
		conditions = append(conditions, fmt.Sprintf("username ILIKE $%d", len(args)))
	}
	if f.Email != "" {
		args = append(args, "%"+f.Email+"%")
		conditions = append(conditions, fmt.Sprintf("email ILIKE $%d", len(args)))
	}
	if f.Query != "" {
		args = append(args, "%"+f.Query+"%")
		n := len(args)
		conditions = append(conditions, fmt.Sprintf("(username ILIKE $%d OR email ILIKE $%d)", n, n))
	}
	if len(f.Roles) > 0 {
		args = append(args, f.Roles)
		conditions = append(conditions, fmt.Sprintf("role = ANY($%d)", len(args)))
	}

	where := ""
	if len(conditions) > 0 {
		where = "WHERE " + strings.Join(conditions, " AND ")
	}

	// total of matching users
	var total int
	if err := r.DB.QueryRow(ctx, "SELECT COUNT(*) FROM users "+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	// one page of them
	query := fmt.Sprintf(
		"SELECT id, username, email, role, created_at FROM users %s ORDER BY %s %s, id ASC LIMIT $%d OFFSET $%d",
		where, f.Sort, f.Order, len(args)+1, len(args)+2)

	rows, err := r.DB.Query(ctx, query, append(args, f.Limit, (f.Page-1)*f.Limit)...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	list := []User{}
	for rows.Next() {
		var u User
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt); err != nil {
			return nil, 0, err
		}
		list = append(list, u)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return list, total, nil
}

// ---------- lookup list ----------

// order is "asc", "desc" or "" (already checked by the handler)
func (r *UserRepository) GetUserSummaries(ctx context.Context, order string) ([]UserSummary, error) {
	orderBy := "id"
	if order == "asc" || order == "desc" {
		orderBy = "username " + order // safe: order can only be "asc" or "desc" here
	}

	rows, err := r.DB.Query(ctx, "SELECT id, username, email, role FROM users ORDER BY "+orderBy)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := []UserSummary{}
	for rows.Next() {
		var u UserSummary
		if err := rows.Scan(&u.ID, &u.Username, &u.Email, &u.Role); err != nil {
			return nil, err
		}
		list = append(list, u)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return list, nil
}

// ---------- Edit Profile ----------
func (r *UserRepository) GetAuthByID(ctx context.Context, id int64) (UserAuth, error) {
	var u UserAuth

	err := r.DB.QueryRow(ctx,
		"SELECT id, username, email, password_hash, role, created_at, COALESCE(mfa_secret_enc, ''), mfa_enabled FROM users WHERE id = $1 ",
		id,
	).Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash, &u.Role, &u.CreatedAt, &u.MFASecretEnc, &u.MFAEnabled)

	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrUserNotFound
	}
	return u, err
}

func (r *UserRepository) UpdateProfile(ctx context.Context, id int64, username string, email string) (User, error) {
	var u User
	// update user profile
	err := r.DB.QueryRow(ctx,
		"UPDATE users SET username = $1, email = $2 WHERE id = $3 RETURNING id, username, email, role, created_at, COALESCE(avatar_object_key, ''), mfa_enabled",
		username, email, id,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt, &u.AvatarObjectKey, &u.MFAEnabled)
	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrUserNotFound
	}

	return u, mapUniqueViolation(err)
}

// UpdateAvatar swaps a user's avatar_object_key and returns the previous key (for GCS cleanup).
func (r *UserRepository) UpdateAvatar(ctx context.Context, id int64, newObjectKey string) (oldObjectKey string, u User, err error) {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return "", u, err
	}
	defer tx.Rollback(ctx)

	// find user, get their current avatar object key (if any), lock the user row for update
	err = tx.QueryRow(ctx,
		// COALSESCE handles null if avatar_object_key is null"
		"SELECT COALESCE(avatar_object_key, '') FROM users WHERE id = $1 FOR UPDATE",
		id,
	).Scan(&oldObjectKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", u, ErrUserNotFound
	}
	if err != nil {
		return "", u, err
	}

	// update avatar_object_key in users to the new object key
	err = tx.QueryRow(ctx,
		"UPDATE users SET avatar_object_key = $1 WHERE id = $2 RETURNING id, username, email, role, created_at, COALESCE(avatar_object_key, ''), mfa_enabled",
		newObjectKey, id,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt, &u.AvatarObjectKey, &u.MFAEnabled)
	if err != nil {
		return "", u, err
	}

	if err := tx.Commit(ctx); err != nil {
		return "", u, err
	}

	// return old ojbect key, user struct, and err
	return oldObjectKey, u, nil
}

// ---------- Reset Password ----------

func (r *UserRepository) GetUserByEmail(ctx context.Context, email string) (User, error) {
	var u User

	err := r.DB.QueryRow(ctx,
		"SELECT id, username, email, role, created_at FROM users WHERE email = $1 ",
		email,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrUserNotFound
	}
	return u, err
}

// save to database
func (r *UserRepository) CreatePasswordResetToken(ctx context.Context, userID int64, tokenHash string, expiresAt time.Time) error {
	// GOAL: mark previous tokens as used and insert new token

	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	// invalidate any unused token from this user
	_, err = tx.Exec(ctx,
		`UPDATE password_reset_tokens 
				SET used_at = NOW() 
				WHERE user_id = $1 
				AND 
				used_at IS NULL`,
		userID)
	if err != nil {
		return err
	}

	// insert new reset token to db
	_, err = tx.Exec(ctx,
		`INSERT INTO password_reset_tokens
		(user_id, token_hash, expires_at)
				VALUES ($1, $2, $3)`,
		userID, tokenHash, expiresAt)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *UserRepository) GetUserByValidResetToken(ctx context.Context, tokenHash string) (User, error) {
	// get user from their reset token to validate password in the handler
	var u User

	err := r.DB.QueryRow(ctx, `
	SELECT u.id, u.username, u.email, u.role, u.created_at 
	FROM password_reset_tokens t 
	JOIN users u ON u.id = t.user_id 
	WHERE t.token_hash = $1 
	AND t.used_at IS NULL
	 AND t.expires_at > NOW()`,
		tokenHash,
	).Scan(&u.ID, &u.Username, &u.Email, &u.Role, &u.CreatedAt)

	if errors.Is(err, pgx.ErrNoRows) {
		return u, ErrInvalidResetToken
	}
	return u, err
}

func (r *UserRepository) ConsumeResetTokenAndUpdatePassword(ctx context.Context, tokenHash string, newPasswordHash string) error {
	tx, err := r.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var userID int64
	// update reset token to used and also return the userID to change their password in the next query
	err = tx.QueryRow(ctx,
		`UPDATE password_reset_tokens
			SET used_at = NOW()
			WHERE token_hash = $1 
			AND
			used_at IS NULL
			AND
			expires_at > NOW()
			RETURNING user_id`,
		tokenHash).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrInvalidResetToken
	}
	if err != nil {
		return err
	}

	// update user hashed passwrod
	_, err = tx.Exec(ctx,
		`UPDATE users SET password_hash = $1 WHERE id = $2`,
		newPasswordHash, userID)
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// ---------- MFA ----------

// save the encrypted secret to DB, after user request MFA setup but before they prove they scanned the qr code
func (r *UserRepository) SavePendingMFASecret(ctx context.Context, userID int64, secretEnc string) error {
	tag, err := r.DB.Exec(ctx, `
        UPDATE users
        SET mfa_secret_enc = $1
        WHERE id = $2
          AND mfa_enabled = false
    `, secretEnc, userID)

	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

// set MFA to true and set the first ever mfa last used step. after user scan qr and enter first OTP
func (r *UserRepository) EnableMFA(ctx context.Context, userID int64, step int64) error {
	tag, err := r.DB.Exec(ctx, `
        UPDATE users
        SET
            mfa_enabled = true,
            mfa_last_used_step = $2
        WHERE id = $1
          AND mfa_enabled = false
    `, userID, step)

	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}

// setting new mfa step in db. to prevent replay attack. making sure that the otp entered hanst been entered before
func (r *UserRepository) ConsumeMFATimeStep(ctx context.Context, userID int64, step int64) error {

	tag, err := r.DB.Exec(ctx, `
        UPDATE users
        SET mfa_last_used_step = $2
        WHERE id = $1
          AND mfa_enabled = true
          AND (
              mfa_last_used_step IS NULL
              OR
              mfa_last_used_step < $2
          )
    `, userID, step)

	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return ErrMFACodeAlreadyUsed
	}

	return nil
}

func (r *UserRepository) DisableMFA(ctx context.Context, userID int64) error {
	tag, err := r.DB.Exec(ctx, `
    	UPDATE users
		SET mfa_enabled = false,
    		mfa_secret_enc = NULL,
    		mfa_last_used_step = NULL
		WHERE id = $1
  		AND mfa_enabled = true
    `, userID)

	if err != nil {
		return err
	}

	if tag.RowsAffected() == 0 {
		return ErrUserNotFound
	}

	return nil
}
