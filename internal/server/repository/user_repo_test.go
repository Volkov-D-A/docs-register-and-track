package repository

import (
	"database/sql"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestUserRepository_GetByLogin(t *testing.T) {
	// Получение пользователя по логину вместе с его ролями (при авторизации)
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewUserRepository(database.Wrap(db))

	login := "testuser"
	id := uuid.New()
	now := time.Now()

	t.Run("success without department", func(t *testing.T) {
		rows := sqlmock.NewRows([]string{
			"id", "login", "password_hash", "last_name", "first_name", "patronymic", "no_patronymic", "position", "is_document_participant", "is_active", "failed_login_attempts",
			"password_changed_at", "password_change_required",
			"d.id", "d.name",
		}).AddRow(
			id, login, "hash", "Test", "User", "", true, "Инженер", true, true, 0, now, false,
			nil, nil, // нет подразделения
		)

		expectedQuery := `SELECT u.id, u.login, u.password_hash, u.last_name, u.first_name, u.patronymic, u.no_patronymic, u.position, u.is_document_participant, u.is_active, u.failed_login_attempts,
	       u.password_changed_at, u.password_change_required,
	       d.id, d.name
	FROM users u
	LEFT JOIN departments d ON u.department_id = d.id WHERE u.login = \$1`

		mock.ExpectQuery(expectedQuery).WithArgs(login).WillReturnRows(rows)

		systemPermissionRows := sqlmock.NewRows([]string{"permission"}).AddRow("admin")
		mock.ExpectQuery(`SELECT permission FROM user_system_permissions WHERE user_id = \$1 AND is_allowed = true`).WithArgs(id).WillReturnRows(systemPermissionRows)

		user, err := repo.GetByLogin(login)

		require.NoError(t, err)
		require.NotNil(t, user)
		assert.Equal(t, id, user.ID)
		assert.Equal(t, login, user.Login)
		assert.Equal(t, "Test User", user.FullName())
		assert.Equal(t, []string{"admin"}, user.SystemPermissions)
		assert.Nil(t, user.Department)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("not found", func(t *testing.T) {
		expectedQuery := `SELECT u.id, u.login, u.password_hash, u.last_name, u.first_name, u.patronymic, u.no_patronymic, u.position, u.is_document_participant, u.is_active, u.failed_login_attempts,
	       u.password_changed_at, u.password_change_required,
	       d.id, d.name
	FROM users u
	LEFT JOIN departments d ON u.department_id = d.id WHERE u.login = \$1`

		mock.ExpectQuery(expectedQuery).WithArgs("unknown").WillReturnError(sql.ErrNoRows)

		user, err := repo.GetByLogin("unknown")

		require.NoError(t, err)
		require.Nil(t, user)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

// Чтение пользователя для авторизации не должно загружать дела подразделения.
func TestUserRepository_GetByIDKeepsAuthenticationStateAndDepartment(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	userID, departmentID := uuid.New(), uuid.New()
	changedAt := time.Now().UTC()
	mock.ExpectQuery(`SELECT(.*)FROM users u(.*)`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "login", "password_hash", "last_name", "first_name", "patronymic", "no_patronymic", "position", "is_document_participant", "is_active", "failed_login_attempts",
			"password_changed_at", "password_change_required", "d.id", "d.name",
		}).AddRow(userID, "user", "hash", "Иванов", "Иван", "", true, "Инженер", true, true, 2, changedAt, true, departmentID, "Отдел"))
	mock.ExpectQuery(`SELECT permission FROM user_system_permissions`).WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"permission"}).AddRow("admin"))
	user, err := NewUserRepository(database.Wrap(db)).GetByID(userID)
	require.NoError(t, err)
	require.NotNil(t, user)
	require.NotNil(t, user.Department)
	assert.Equal(t, departmentID, user.Department.ID)
	assert.Equal(t, "Отдел", user.Department.Name)
	assert.Equal(t, &departmentID, user.DepartmentID)
	assert.Equal(t, &changedAt, user.PasswordChangedAt)
	assert.True(t, user.PasswordChangeRequired)
	assert.Equal(t, "hash", user.PasswordHash)
	assert.Equal(t, 2, user.FailedLoginAttempts)
	assert.Equal(t, []string{"admin"}, user.SystemPermissions)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserRepositoryIncrementFailedLoginAttemptsWithOutboxRollsBackOnEnqueueFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserRepository(database.Wrap(db))
	repo.SetOutbox(NewOutboxRepository(database.Wrap(db)))
	userID := uuid.New()
	event := models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "user:" + userID.String() + ":locked", Payload: `{}`}

	mock.ExpectBegin()
	mock.ExpectExec("SAVEPOINT login_attempt").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectQuery(`UPDATE users SET failed_login_attempts`).WithArgs(userID).WillReturnRows(sqlmock.NewRows([]string{"failed_login_attempts", "is_active"}).AddRow(5, false))
	mock.ExpectExec("SET CONSTRAINTS active_administrator_required_after_user_update IMMEDIATE").WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectExec(`UPDATE server_sessions SET revoked_at`).WithArgs(userID).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs(event.EventType, event.DeduplicationKey, event.Payload).WillReturnError(assert.AnError)
	mock.ExpectRollback()

	_, _, err = repo.IncrementFailedLoginAttemptsWithOutbox(userID, event)
	require.ErrorIs(t, err, assert.AnError)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserRepositoryResetPasswordWithOutboxRequiresChangeAndRevokesSessions(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserRepository(database.Wrap(db))
	repo.SetOutbox(NewOutboxRepository(database.Wrap(db)))
	userID := uuid.New()
	event := models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "user:" + userID.String() + ":password-reset", Payload: `{}`}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE users SET password_hash=.*password_change_required=true`).
		WithArgs(sqlmock.AnyArg(), userID).
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`UPDATE server_sessions SET revoked_at`).
		WithArgs(userID).
		WillReturnResult(sqlmock.NewResult(0, 2))
	mock.ExpectExec(`INSERT INTO event_outbox`).
		WithArgs(event.EventType, event.DeduplicationKey, event.Payload).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	require.NoError(t, repo.ResetPasswordWithOutbox(userID, "TemporaryPassw0rd!", []models.OutboxEvent{event}))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserRepositoryUpdateProfileWithOutboxIsAtomic(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()
	repo := NewUserRepository(database.Wrap(db))
	repo.SetOutbox(NewOutboxRepository(database.Wrap(db)))
	userID := uuid.New()
	effect := models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "profile:update", Payload: `{}`}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE users SET login`).WithArgs("renamed", "Renamed", "User", "", true, userID, "").WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs(effect.EventType, effect.DeduplicationKey, effect.Payload).WillReturnError(assert.AnError)
	mock.ExpectRollback()

	err = repo.UpdateProfileWithOutbox(userID, models.UpdateProfileRequest{Login: "renamed", LastName: "Renamed", FirstName: "User", Patronymic: "", NoPatronymic: true}, []models.OutboxEvent{effect})

	require.ErrorIs(t, err, assert.AnError)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserRepository_CreateInitialAdmin(t *testing.T) {
	t.Run("creates user and admin permission in one transaction", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()
		repo := NewUserRepository(database.Wrap(db))
		userID := uuid.New()

		mock.ExpectBegin()
		mock.ExpectExec(`SELECT pg_advisory_xact_lock\(\$1\)`).WithArgs(initialSetupAdvisoryLockID).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`INSERT INTO users`).WithArgs("password-hash", "Иванов", "Иван", "", true, "").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(userID))
		mock.ExpectExec(`INSERT INTO user_system_permissions`).WithArgs(userID, models.SystemPermissionAdmin).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		err = repo.CreateInitialAdmin("password-hash", models.InitialSetupRequest{LastName: "Иванов", FirstName: "Иван", NoPatronymic: true})

		require.NoError(t, err)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("rolls back when granting permission fails", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()
		repo := NewUserRepository(database.Wrap(db))
		userID := uuid.New()

		mock.ExpectBegin()
		mock.ExpectExec(`SELECT pg_advisory_xact_lock\(\$1\)`).WithArgs(initialSetupAdvisoryLockID).
			WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
		mock.ExpectQuery(`INSERT INTO users`).WithArgs("password-hash", "Иванов", "Иван", "", true, "").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(userID))
		mock.ExpectExec(`INSERT INTO user_system_permissions`).WithArgs(userID, models.SystemPermissionAdmin).
			WillReturnError(sql.ErrConnDone)
		mock.ExpectRollback()

		err = repo.CreateInitialAdmin("password-hash", models.InitialSetupRequest{LastName: "Иванов", FirstName: "Иван", NoPatronymic: true})

		require.ErrorIs(t, err, sql.ErrConnDone)
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_GetAll(t *testing.T) {
	// Получение списка всех пользователей системы с подгрузкой их подразделений и ролей
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewUserRepository(database.Wrap(db))
	uid := uuid.New()
	depID := uuid.New()

	mock.ExpectQuery(`SELECT(.*)FROM users u(.*)`).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "login", "last_name", "first_name", "patronymic", "no_patronymic", "position", "is_document_participant", "is_active", "failed_login_attempts",
			"d.id", "d.name", "birth_date",
		}).AddRow(uid, "user1", "User", "One", "", true, "Инженер", true, false, 5, depID, "IT Dept", "2000-02-29"))

	// Expect system permissions
	mock.ExpectQuery(`SELECT(.*)FROM user_system_permissions(.*)`).
		WithArgs(pq.Array([]uuid.UUID{uid})).
		WillReturnRows(sqlmock.NewRows([]string{"user_id", "permission"}).AddRow(uid, "admin"))

	users, err := repo.GetAll()
	require.NoError(t, err)
	require.Len(t, users, 1)
	assert.Equal(t, "2000-02-29", users[0].BirthDate)
	assert.Equal(t, "Инженер", users[0].Position)
	assert.Equal(t, "user1", users[0].Login)
	assert.Equal(t, 5, users[0].FailedLoginAttempts)
	assert.Equal(t, []string{"admin"}, users[0].SystemPermissions)
	require.NotNil(t, users[0].Department)
	assert.Equal(t, "IT Dept", users[0].Department.Name)
	assert.Equal(t, depID, users[0].Department.ID)

	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserRepository_Create(t *testing.T) {
	// Создание новой учетной записи пользователя и назначение ему ролей
	t.Run("success", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewUserRepository(database.Wrap(db))

		req := models.CreateUserRequest{
			Login:    "newuser",
			Password: "Password123!",
			LastName: "New", FirstName: "User", Patronymic: "", NoPatronymic: true,
			IsDocumentParticipant: true,
		}

		mock.ExpectBegin()
		uid := uuid.New()

		mock.ExpectQuery(`INSERT INTO users`).
			WithArgs(req.Login, sqlmock.AnyArg(), req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, nil, req.IsDocumentParticipant, req.PasswordChangeRequired, req.Position, req.BirthDate).
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow(uid))

		mock.ExpectCommit()

		// getByCondition inside GetByID
		mock.ExpectQuery(`SELECT(.*)FROM users u(.*)`).
			WithArgs(uid).
			WillReturnRows(sqlmock.NewRows([]string{
				"id", "login", "password_hash", "last_name", "first_name", "patronymic", "no_patronymic", "position", "is_document_participant", "is_active", "failed_login_attempts",
				"password_changed_at", "password_change_required",
				"d.id", "d.name",
			}).AddRow(uid, req.Login, "hash", req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, req.Position, true, true, 0, time.Now(), false, nil, nil))
		mock.ExpectQuery(`SELECT permission FROM user_system_permissions WHERE user_id = \$1 AND is_allowed = true`).
			WithArgs(uid).
			WillReturnRows(sqlmock.NewRows([]string{"permission"}))

		user, err := repo.CreateWithOutbox(req, nil)
		require.NoError(t, err)
		require.NotNil(t, user)
		assert.Equal(t, req.Login, user.Login)
		require.NoError(t, mock.ExpectationsWereMet())
	})

	t.Run("weak password returns validation error", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		require.NoError(t, err)
		defer db.Close()

		repo := NewUserRepository(database.Wrap(db))

		user, err := repo.CreateWithOutbox(models.CreateUserRequest{
			Login:    "newuser",
			Password: "weak",
			LastName: "New", FirstName: "User", Patronymic: "", NoPatronymic: true,
		}, nil)

		require.Error(t, err)
		assert.Nil(t, user)
		appErr, ok := models.AsAppError(err)
		require.True(t, ok)
		assert.Equal(t, "VALIDATION_ERROR", appErr.Kind)
		assert.Equal(t, 400, appErr.Code)
		assert.Contains(t, appErr.Message, "минимум 8 символов")
		require.NoError(t, mock.ExpectationsWereMet())
	})
}

func TestUserRepository_Update(t *testing.T) {
	// Обновление данных пользователя и переназначение его ролей
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewUserRepository(database.Wrap(db))
	uid := uuid.New()
	req := models.UpdateUserRequest{
		ID:       uid.String(),
		Login:    "upduser",
		LastName: "Upd", FirstName: "User", Patronymic: "", NoPatronymic: true,
		IsActive:              false,
		IsDocumentParticipant: true,
	}

	mock.ExpectBegin()
	mock.ExpectExec(`UPDATE users SET`).
		WithArgs(req.Login, req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, req.IsActive, nil, req.IsDocumentParticipant, uid, req.Position, req.BirthDate).
		WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`UPDATE server_sessions SET revoked_at`).
		WithArgs(uid).
		WillReturnResult(sqlmock.NewResult(0, 2))

	mock.ExpectCommit()

	// getByCondition
	mock.ExpectQuery(`SELECT(.*)FROM users u(.*)`).
		WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "login", "password_hash", "last_name", "first_name", "patronymic", "no_patronymic", "position", "is_document_participant", "is_active", "failed_login_attempts",
			"password_changed_at", "password_change_required",
			"d.id", "d.name",
		}).AddRow(uid, req.Login, "hash", req.LastName, req.FirstName, req.Patronymic, req.NoPatronymic, req.Position, true, req.IsActive, 0, time.Now(), false, nil, nil))
	mock.ExpectQuery(`SELECT permission FROM user_system_permissions WHERE user_id = \$1 AND is_allowed = true`).
		WithArgs(uid).
		WillReturnRows(sqlmock.NewRows([]string{"permission"}))

	user, err := repo.UpdateWithOutbox(req, nil)
	require.NoError(t, err)
	require.NotNil(t, user)
	assert.Equal(t, req.Login, user.Login)
	assert.False(t, user.IsActive)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestUserRepository_OtherMethods(t *testing.T) {
	// Проверка дополнительных профильных методов работы с пользователями
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := NewUserRepository(database.Wrap(db))
	uid := uuid.New()

	t.Run("UpdatePassword", func(t *testing.T) {
		// Изменение пароля (передача нового хеша)
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE users SET password_hash`).
			WithArgs("newhash", false, uid).
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectExec(`UPDATE server_sessions SET revoked_at`).
			WithArgs(uid).
			WillReturnResult(sqlmock.NewResult(0, 2))
		mock.ExpectCommit()

		err = repo.UpdatePassword(uid, "newhash")
		require.NoError(t, err)
	})

	t.Run("UpdateProfile", func(t *testing.T) {
		// Редактирование собственного профиля пользователем
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE users SET login(.*)last_name(.*)`).
			WithArgs("newlog", "newname", "User", "", true, uid, "").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectCommit()

		err = repo.UpdateProfileWithOutbox(uid, models.UpdateProfileRequest{Login: "newlog", LastName: "newname", FirstName: "User", Patronymic: "", NoPatronymic: true}, nil)
		require.NoError(t, err)
	})

	t.Run("IncrementFailedLoginAttempts", func(t *testing.T) {
		repo.SetOutbox(NewOutboxRepository(repo.db))
		event := models.OutboxEvent{EventType: models.OutboxEventAudit, DeduplicationKey: "test-lock:" + uid.String(), Payload: `{}`}
		mock.ExpectBegin()
		mock.ExpectExec("SAVEPOINT login_attempt").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectQuery(`UPDATE users`).
			WithArgs(uid).
			WillReturnRows(sqlmock.NewRows([]string{"failed_login_attempts", "is_active"}).AddRow(5, false))
		mock.ExpectExec("SET CONSTRAINTS active_administrator_required_after_user_update IMMEDIATE").WillReturnResult(sqlmock.NewResult(0, 0))
		mock.ExpectExec(`UPDATE server_sessions SET revoked_at`).
			WithArgs(uid).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec(`INSERT INTO event_outbox`).WithArgs(event.EventType, event.DeduplicationKey, event.Payload).WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectCommit()

		attempts, isActive, err := repo.IncrementFailedLoginAttemptsWithOutbox(uid, event)
		require.NoError(t, err)
		assert.Equal(t, 5, attempts)
		assert.False(t, isActive)
	})

	t.Run("CountUsers", func(t *testing.T) {
		// Подсчет общего количества пользователей
		mock.ExpectQuery(`SELECT COUNT\(\*\) FROM users`).
			WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(5))

		count, err := repo.CountUsers()
		require.NoError(t, err)
		assert.Equal(t, 5, count)
	})

	require.NoError(t, mock.ExpectationsWereMet())
}
