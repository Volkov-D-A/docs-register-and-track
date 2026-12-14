package repository

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

type ServerSessionRepository struct {
	db *database.DB
}

func NewServerSessionRepository(db *database.DB) *ServerSessionRepository {
	return &ServerSessionRepository{db: db}
}

// Create takes the same user row lock as password changes. If a password
// change wins the lock, PostgreSQL rechecks the verified hash before inserting.
// If session creation wins, the later password change revokes the new session.
func (r *ServerSessionRepository) Create(userID uuid.UUID, verifiedHash string, tokenHash []byte, expiresAt time.Time) (bool, error) {
	today := time.Now().In(models.OrganizationLocation()).Format(time.DateOnly)
	var greet bool
	err := r.db.QueryRow(`
		WITH verified_user AS (
			SELECT id, COALESCE(
				to_char(birth_date, 'MM-DD') = to_char($5::date, 'MM-DD')
				AND birthday_greeted_year IS DISTINCT FROM EXTRACT(YEAR FROM $5::date)::int,
				false
			) AS greet
			FROM users
			WHERE id = $1 AND password_hash = $2 AND is_active AND NOT password_change_required
			FOR UPDATE
		), updated AS (
			UPDATE users u SET failed_login_attempts = 0,
				birthday_greeted_year = CASE WHEN v.greet THEN EXTRACT(YEAR FROM $5::date)::int
					ELSE u.birthday_greeted_year END
			FROM verified_user v WHERE u.id = v.id RETURNING u.id, v.greet
		), created AS (
			INSERT INTO server_sessions (user_id, token_hash, expires_at)
			SELECT id, $3, $4 FROM updated RETURNING user_id
		)
		SELECT greet FROM updated JOIN created ON created.user_id = updated.id
	`, userID, verifiedHash, tokenHash, expiresAt, today).Scan(&greet)
	if err == sql.ErrNoRows {
		return false, models.ErrInvalidCredentials
	}
	if err != nil {
		return false, fmt.Errorf("create server session: %w", err)
	}
	return greet, nil
}

func (r *ServerSessionRepository) GetActiveByTokenHash(tokenHash []byte, now time.Time) (*models.ServerSession, error) {
	session := &models.ServerSession{}
	err := r.db.QueryRow(`
		UPDATE server_sessions
		SET last_seen_at = $2
		WHERE token_hash = $1 AND revoked_at IS NULL AND expires_at > $2
		RETURNING user_id
	`, tokenHash, now).Scan(&session.UserID)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("get active server session: %w", err)
	}
	return session, nil
}

func (r *ServerSessionRepository) RevokeByTokenHash(tokenHash []byte, now time.Time) error {
	_, err := r.db.Exec(`UPDATE server_sessions SET revoked_at = COALESCE(revoked_at, $2) WHERE token_hash = $1`, tokenHash, now)
	if err != nil {
		return fmt.Errorf("revoke server session: %w", err)
	}
	return nil
}

func (r *ServerSessionRepository) DeleteExpired(before time.Time) (int64, error) {
	result, err := r.db.Exec(`DELETE FROM server_sessions WHERE expires_at < $1 OR (revoked_at IS NOT NULL AND revoked_at < $1)`, before)
	if err != nil {
		return 0, fmt.Errorf("delete expired server sessions: %w", err)
	}
	return result.RowsAffected()
}

// Activity returns valid sessions and distinct recently active users.
func (r *ServerSessionRepository) Activity(now, activeSince time.Time) (int, int, error) {
	var sessions, users int
	err := r.db.QueryRow(`
		SELECT COUNT(*), COUNT(DISTINCT user_id) FILTER (WHERE last_seen_at >= $2)
		FROM server_sessions
		WHERE revoked_at IS NULL AND expires_at > $1
	`, now, activeSince).Scan(&sessions, &users)
	if err != nil {
		return 0, 0, fmt.Errorf("get server session activity: %w", err)
	}
	return sessions, users, nil
}
