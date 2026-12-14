package repository

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
)

// UserRepository предоставляет методы для работы с пользователями в БД.
type UserRepository struct {
	db     *database.DB
	outbox *OutboxRepository
}

func (r *UserRepository) SetOutbox(outbox *OutboxRepository) { r.outbox = outbox }

const initialSetupAdvisoryLockID int64 = 78652402

// NewUserRepository создает новый экземпляр UserRepository.
func NewUserRepository(db *database.DB) *UserRepository {
	return &UserRepository{db: db}
}

// userSelectBase — базовый SELECT для получения пользователя с department.
const userSelectBase = `
	SELECT u.id, u.login, u.password_hash, u.last_name, u.first_name, u.patronymic, u.no_patronymic, u.position, u.is_document_participant, u.is_active, u.failed_login_attempts,
	       u.password_changed_at, u.password_change_required,
	       d.id, d.name
	FROM users u
	LEFT JOIN departments d ON u.department_id = d.id`

// getUserByCondition — общий метод для получения пользователя по произвольному условию WHERE.
func (r *UserRepository) getUserByCondition(whereClause string, arg interface{}) (*models.User, error) {
	user := &models.User{}

	var departmentID sql.NullString
	var departmentName sql.NullString

	query := userSelectBase + " " + whereClause
	err := r.db.QueryRow(query, arg).Scan(
		&user.ID, &user.Login, &user.PasswordHash, &user.LastName, &user.FirstName, &user.Patronymic, &user.NoPatronymic, &user.Position,
		&user.IsDocumentParticipant, &user.IsActive, &user.FailedLoginAttempts,
		&user.PasswordChangedAt, &user.PasswordChangeRequired,
		&departmentID, &departmentName,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get user: %w", err)
	}

	if departmentID.Valid {
		uid, _ := uuid.Parse(departmentID.String)
		user.DepartmentID = &uid
		user.Department = &models.Department{
			ID:   uid,
			Name: departmentName.String,
		}
	}

	systemPermissions, err := r.GetUserSystemPermissions(user.ID)
	if err != nil {
		return nil, err
	}
	user.SystemPermissions = systemPermissions

	return user, nil
}

// GetByLogin возвращает пользователя по его логину.
func (r *UserRepository) GetByLogin(login string) (*models.User, error) {
	return r.getUserByCondition("WHERE u.login = $1", login)
}

// GetByID возвращает пользователя по его ID.
func (r *UserRepository) GetByID(id uuid.UUID) (*models.User, error) {
	return r.getUserByCondition("WHERE u.id = $1", id)
}

// GetAll возвращает список всех пользователей.
func (r *UserRepository) GetAll() ([]models.User, error) {
	rows, err := r.db.Query(`
		SELECT u.id, u.login, u.last_name, u.first_name, u.patronymic, u.no_patronymic, u.position, u.is_document_participant, u.is_active, u.failed_login_attempts,
		       d.id, d.name, COALESCE(to_char(u.birth_date, 'YYYY-MM-DD'), '')
		FROM users u
		LEFT JOIN departments d ON u.department_id = d.id
		ORDER BY u.full_name
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to get all users: %w", err)
	}
	defer rows.Close()

	users := make([]models.User, 0)
	userIDs := make([]uuid.UUID, 0)

	for rows.Next() {
		var user models.User
		var departmentID sql.NullString
		var departmentName sql.NullString

		if err := rows.Scan(
			&user.ID, &user.Login, &user.LastName, &user.FirstName, &user.Patronymic, &user.NoPatronymic, &user.Position,
			&user.IsDocumentParticipant, &user.IsActive, &user.FailedLoginAttempts,
			&departmentID, &departmentName, &user.BirthDate,
		); err != nil {
			return nil, err
		}

		if departmentID.Valid {
			uid, _ := uuid.Parse(departmentID.String)
			user.DepartmentID = &uid
			user.Department = &models.Department{
				ID:   uid,
				Name: departmentName.String,
			}
		}

		userIDs = append(userIDs, user.ID)
		users = append(users, user)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(users) == 0 {
		return users, nil
	}

	if err := r.batchLoadUserSystemPermissions(users, userIDs); err != nil {
		return nil, err
	}

	return users, nil
}

func (r *UserRepository) CreateWithOutbox(req models.CreateUserRequest, effects []models.OutboxEvent) (*models.User, error) {
	if err := security.ValidatePassword(req.Password); err != nil {
		return nil, models.NewBadRequestWrapped(err.Error(), err)
	}
	hash, err := security.HashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	var depID *uuid.UUID
	if req.DepartmentID != "" {
		if id, parseErr := uuid.Parse(req.DepartmentID); parseErr == nil {
			depID = &id
		}
	}
	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()
	var id uuid.UUID
	if err := tx.QueryRow(`INSERT INTO users (login, password_hash, last_name, first_name, patronymic, no_patronymic, department_id, is_document_participant, password_changed_at, password_change_required, position, birth_date) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, CURRENT_TIMESTAMP, $9, $10, NULLIF($11::text,'')::date) RETURNING id`, req.Login, hash, req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, depID, req.IsDocumentParticipant, req.PasswordChangeRequired, req.Position, req.BirthDate).Scan(&id); err != nil {
		return nil, fmt.Errorf("failed to create user: %w", err)
	}
	if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetByID(id)
}

// CreateInitialAdmin создаёт первого администратора и его системное право в одной транзакции.
// Межпроцессная advisory lock предотвращает параллельное выполнение первичной настройки.
func (r *UserRepository) CreateInitialAdmin(passwordHash string, req models.InitialSetupRequest) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin initial setup transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock($1)`, initialSetupAdvisoryLockID); err != nil {
		return fmt.Errorf("failed to lock initial setup: %w", err)
	}

	var usersCount int
	if err := tx.QueryRow(`SELECT COUNT(*) FROM users`).Scan(&usersCount); err != nil {
		return fmt.Errorf("failed to count users during initial setup: %w", err)
	}
	if usersCount > 0 {
		return models.NewConflict("начальная настройка уже выполнена")
	}

	var userID uuid.UUID
	if err := tx.QueryRow(`
		INSERT INTO users (login, password_hash, last_name, first_name, patronymic, no_patronymic, is_document_participant, password_changed_at, password_change_required, position)
		VALUES ('admin', $1, $2, $3, $4, $5, false, CURRENT_TIMESTAMP, false, $6)
		RETURNING id
	`, passwordHash, req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, req.Position).Scan(&userID); err != nil {
		return fmt.Errorf("failed to create initial administrator: %w", err)
	}

	if _, err := tx.Exec(`
		INSERT INTO user_system_permissions (user_id, permission, is_allowed)
		VALUES ($1, $2, true)
	`, userID, models.SystemPermissionAdmin); err != nil {
		return fmt.Errorf("failed to grant initial administrator permission: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit initial setup: %w", err)
	}
	return nil
}

func (r *UserRepository) UpdateWithOutbox(req models.UpdateUserRequest, effects []models.OutboxEvent) (*models.User, error) {
	uid, err := uuid.Parse(req.ID)
	if err != nil {
		return nil, fmt.Errorf("invalid user ID: %w", err)
	}
	var depID *uuid.UUID
	if req.DepartmentID != "" {
		if id, parseErr := uuid.Parse(req.DepartmentID); parseErr == nil {
			depID = &id
		}
	}
	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE users SET login=$1, last_name=$2, first_name=$3, patronymic=$4, no_patronymic=$5, is_active=$6, department_id=$7, is_document_participant=$8, position=$10, birth_date=CASE WHEN $11::text IS NULL THEN birth_date ELSE NULLIF($11::text,'')::date END, failed_login_attempts=CASE WHEN is_active=false AND $6=true THEN 0 ELSE failed_login_attempts END WHERE id=$9`, req.Login, req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, req.IsActive, depID, req.IsDocumentParticipant, uid, req.Position, req.BirthDate)
	if err != nil {
		return nil, fmt.Errorf("failed to update user: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("read updated user count: %w", err)
	}
	if affected == 0 {
		return nil, models.NewNotFound("пользователь не найден")
	}
	if !req.IsActive {
		if _, err := tx.Exec(`UPDATE server_sessions SET revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP) WHERE user_id = $1 AND revoked_at IS NULL`, uid); err != nil {
			return nil, fmt.Errorf("failed to revoke deactivated user sessions: %w", err)
		}
	}
	if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetByID(uid)
}

// GetUserSystemPermissions возвращает список системных прав пользователя по его ID.
func (r *UserRepository) GetUserSystemPermissions(userID uuid.UUID) ([]string, error) {
	rows, err := r.db.Query(`
		SELECT permission FROM user_system_permissions WHERE user_id = $1 AND is_allowed = true
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("failed to get user system permissions: %w", err)
	}
	defer rows.Close()

	permissions := make([]string, 0)
	for rows.Next() {
		var permission string
		if err := rows.Scan(&permission); err != nil {
			return nil, err
		}
		permissions = append(permissions, permission)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return permissions, nil
}

// UpdatePassword обновляет хэш пароля пользователя.
func (r *UserRepository) UpdatePassword(userID uuid.UUID, newPasswordHash string) error {
	return r.updatePassword(userID, newPasswordHash, false)
}

func (r *UserRepository) updatePassword(userID uuid.UUID, newPasswordHash string, changeRequired bool) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin password update: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.Exec(`
		UPDATE users
		SET password_hash = $1,
		    failed_login_attempts = 0,
		    password_changed_at = CURRENT_TIMESTAMP,
		    password_change_required = $2
		WHERE id = $3
	`, newPasswordHash, changeRequired, userID)

	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to check updated password rows: %w", err)
	}
	if affected == 0 {
		return models.NewNotFound("пользователь не найден")
	}
	if _, err := tx.Exec(`UPDATE server_sessions SET revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP) WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return fmt.Errorf("failed to revoke user sessions after password update: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("failed to commit password update: %w", err)
	}
	return nil
}

func (r *UserRepository) ResetPasswordWithOutbox(userID uuid.UUID, newPassword string, effects []models.OutboxEvent) error {
	if err := security.ValidatePassword(newPassword); err != nil {
		return models.NewBadRequestWrapped(err.Error(), err)
	}
	hash, err := security.HashPassword(newPassword)
	if err != nil {
		return err
	}
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE users SET password_hash=$1, failed_login_attempts=0, password_changed_at=CURRENT_TIMESTAMP, password_change_required=true WHERE id=$2`, hash, userID)
	if err != nil {
		return fmt.Errorf("failed to update password: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return models.NewNotFound("пользователь не найден")
	}
	if _, err := tx.Exec(`UPDATE server_sessions SET revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP) WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
		return fmt.Errorf("failed to revoke user sessions after password reset: %w", err)
	}
	if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
		return err
	}
	return tx.Commit()
}

func (r *UserRepository) UpdateProfileWithOutbox(userID uuid.UUID, req models.UpdateProfileRequest, effects []models.OutboxEvent) error {
	return r.updateProfile(userID, req, effects)
}

func (r *UserRepository) updateProfile(userID uuid.UUID, req models.UpdateProfileRequest, effects []models.OutboxEvent) error {
	tx, err := r.db.Begin()
	if err != nil {
		return fmt.Errorf("failed to begin profile update: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.Exec(`
		UPDATE users SET login = $1, last_name = $2, first_name = $3, patronymic = $4, no_patronymic = $5, position = $7
		WHERE id = $6
	`, req.Login, req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, userID, req.Position)
	if err != nil {
		return fmt.Errorf("failed to update profile: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read updated profile count: %w", err)
	}
	if affected == 0 {
		return models.NewNotFound("пользователь не найден")
	}
	if effects != nil {
		if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// IncrementFailedLoginAttemptsWithOutbox writes the lock audit only for the
// transition that reaches the lock threshold, in the same transaction.
func (r *UserRepository) IncrementFailedLoginAttemptsWithOutbox(userID uuid.UUID, lockEffect models.OutboxEvent) (int, bool, error) {
	if r.outbox == nil {
		return 0, false, ErrOutboxNotConfigured
	}
	tx, err := r.db.Begin()
	if err != nil {
		return 0, false, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("SAVEPOINT login_attempt"); err != nil {
		return 0, false, err
	}
	var attempts int
	var isActive bool
	if err := tx.QueryRow(`UPDATE users SET failed_login_attempts = failed_login_attempts + 1, is_active = CASE WHEN failed_login_attempts + 1 >= 5 THEN false ELSE is_active END WHERE id = $1 RETURNING failed_login_attempts, is_active`, userID).Scan(&attempts, &isActive); err != nil {
		return 0, false, fmt.Errorf("failed to increment failed login attempts: %w", err)
	}
	if !isActive {
		// Check the invariant before publishing lock effects. The savepoint
		// lets the same transaction record a protected last administrator.
		if _, err := tx.Exec("SET CONSTRAINTS active_administrator_required_after_user_update IMMEDIATE"); err != nil {
			if !IsActiveAdministratorInvariant(err) {
				return 0, false, err
			}
			if _, err := tx.Exec("ROLLBACK TO SAVEPOINT login_attempt"); err != nil {
				return 0, false, err
			}
			return r.recordProtectedAdministratorAttempt(tx, userID, lockEffect)
		}
		if _, err := tx.Exec(`UPDATE server_sessions SET revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP) WHERE user_id = $1 AND revoked_at IS NULL`, userID); err != nil {
			return 0, false, fmt.Errorf("failed to revoke locked user sessions: %w", err)
		}
	}
	if attempts == 5 && !isActive {
		if err := r.outbox.EnqueueTx(tx, lockEffect); err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return attempts, isActive, nil
}

func IsActiveAdministratorInvariant(err error) bool {
	var pgErr *pq.Error
	return errors.As(err, &pgErr) && pgErr.Code == "P0001" && pgErr.Message == "at least one active administrator must remain"
}

func (r *UserRepository) recordProtectedAdministratorAttempt(tx *sql.Tx, userID uuid.UUID, effect models.OutboxEvent) (int, bool, error) {
	var previous int
	if err := tx.QueryRow(`SELECT failed_login_attempts FROM users WHERE id=$1 AND is_active FOR UPDATE`, userID).Scan(&previous); err != nil {
		return 0, false, err
	}
	const threshold = 5
	if previous < threshold {
		if _, err := tx.Exec(`UPDATE users SET failed_login_attempts=$2 WHERE id=$1`, userID, threshold); err != nil {
			return 0, false, err
		}
		var audit models.CreateAdminAuditLogRequest
		if err := json.Unmarshal([]byte(effect.Payload), &audit); err != nil {
			return 0, false, err
		}
		audit.Action = "USER_LOCK_PROTECTED"
		audit.Details = "Достигнут предел неверных попыток. Учётная запись последнего активного администратора сохранена."
		raw, err := json.Marshal(audit)
		if err != nil {
			return 0, false, err
		}
		effect.Payload = string(raw)
		if err := r.outbox.EnqueueTx(tx, effect); err != nil {
			return 0, false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, false, err
	}
	return threshold, true, nil
}

// batchLoadUserSystemPermissions загружает системные права пользователей одним SQL-запросом.
func (r *UserRepository) batchLoadUserSystemPermissions(users []models.User, userIDs []uuid.UUID) error {
	if len(userIDs) == 0 {
		return nil
	}

	userIndex := make(map[uuid.UUID]int, len(userIDs))
	for i, uid := range userIDs {
		userIndex[uid] = i
	}

	rows, err := r.db.Query(`
		SELECT user_id, permission
		FROM user_system_permissions
		WHERE user_id = ANY($1) AND is_allowed = true
	`, pq.Array(userIDs))
	if err != nil {
		return fmt.Errorf("failed to batch load user system permissions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var userID uuid.UUID
		var permission string
		if err := rows.Scan(&userID, &permission); err != nil {
			return err
		}
		if idx, ok := userIndex[userID]; ok {
			users[idx].SystemPermissions = append(users[idx].SystemPermissions, permission)
		}
	}
	return rows.Err()
}

// CountUsers возвращает общее количество пользователей в базе данных.
func (r *UserRepository) CountUsers() (int, error) {
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count)
	return count, err
}
