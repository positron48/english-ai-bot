package repository

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"tgbot-skeleton/internal/models"

	"github.com/jackc/pgx/v5/pgconn"
)

// ErrIdentityConflict covers a credential already in use or an attempt to
// replace an existing sign-in method. No owner information is returned.
var ErrIdentityConflict = errors.New("sign-in method already linked")

// GoogleEmail is deliberately separate from the profile projection so the
// address is not included in unrelated user lists or logs.
func (r *UserRepository) GoogleEmail(ctx context.Context, userID int64) (string, error) {
	var email string
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(google_email, '') FROM users WHERE id = ? AND google_sub IS NOT NULL`, userID).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return email, err
}

// GetUserByGoogleSub uses the verified, opaque subject, never an address.
func (r *UserRepository) GetUserByGoogleSub(ctx context.Context, sub string) (*models.User, error) {
	user, err := scanUser(r.db.QueryRowContext(ctx, `SELECT `+userSelectColumns+` FROM users WHERE google_sub = ?`, sub))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return user, err
}

// CreateGoogleUser is insert-only. A concurrent registration must not turn
// into an implicit login or a change to an existing account.
func (r *UserRepository) CreateGoogleUser(ctx context.Context, sub, email string) (*models.User, error) {
	if strings.TrimSpace(sub) == "" {
		return nil, errors.New("missing Google subject")
	}
	user, err := scanUser(r.db.QueryRowContext(ctx, `
		INSERT INTO users (google_sub, google_email) VALUES (?, NULLIF(?, ''))
		ON CONFLICT (google_sub) DO NOTHING RETURNING `+userSelectColumns, sub, strings.TrimSpace(email)))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrIdentityConflict
	}
	return user, err
}

// LinkGoogle and LinkTelegram guard the destination row in the UPDATE and rely
// on the unique index for the other direction. Even concurrent requests cannot
// replace a credential, claim a second account or move its history.
func (r *UserRepository) LinkGoogle(ctx context.Context, userID int64, sub, email string) error {
	if strings.TrimSpace(sub) == "" {
		return errors.New("missing Google subject")
	}
	return checkIdentityUpdate(r.db.ExecContext(ctx, `
		UPDATE users SET google_sub = $2, google_email = NULLIF($3, ''),
			updated_at = CASE WHEN google_sub IS NULL OR google_email IS DISTINCT FROM NULLIF($3, '')
				THEN CURRENT_TIMESTAMP ELSE updated_at END
		WHERE id = $1 AND (google_sub IS NULL OR google_sub = $2)`, userID, sub, strings.TrimSpace(email)))
}

func (r *UserRepository) LinkTelegram(ctx context.Context, userID, telegramID int64, username string) error {
	if telegramID <= 0 {
		return errors.New("invalid Telegram identifier")
	}
	return checkIdentityUpdate(r.db.ExecContext(ctx, `
		UPDATE users SET telegram_id = $2, telegram_username = NULLIF($3, ''),
			updated_at = CASE WHEN telegram_id IS NULL OR telegram_username IS DISTINCT FROM NULLIF($3, '')
				THEN CURRENT_TIMESTAMP ELSE updated_at END
		WHERE id = $1 AND (telegram_id IS NULL OR telegram_id = $2)`, userID, telegramID, username))
}

func checkIdentityUpdate(result sql.Result, err error) error {
	if err != nil {
		var pg *pgconn.PgError
		if errors.As(err, &pg) && pg.Code == "23505" {
			return ErrIdentityConflict
		}
		return err
	}
	n, err := result.RowsAffected()
	if err == nil && n == 0 {
		return ErrIdentityConflict
	}
	return err
}
