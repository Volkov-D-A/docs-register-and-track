package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	servereffects "github.com/Volkov-D-A/docs-register-and-track/internal/server/effects"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/repository"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
)

type userManagementStore interface {
	GetAll() ([]models.User, error)
	GetByID(uuid.UUID) (*models.User, error)
	CreateWithOutbox(models.CreateUserRequest, []models.OutboxEvent) (*models.User, error)
	UpdateWithOutbox(models.UpdateUserRequest, []models.OutboxEvent) (*models.User, error)
	ResetPasswordWithOutbox(uuid.UUID, string, []models.OutboxEvent) error
	UpdateProfileWithOutbox(uuid.UUID, models.UpdateProfileRequest, []models.OutboxEvent) error
}

type resetPasswordResponse struct {
	TemporaryPassword string `json:"temporaryPassword"`
}

func (api *managementAPI) listUsers(w http.ResponseWriter, _ *http.Request) {
	users, err := api.userCommands.GetAll()
	if err != nil {
		writeUserError(w, err)
		return
	}
	result := dto.MapUsers(users)
	for i := range users {
		result[i].BirthDate = users[i].BirthDate
	}
	writeJSON(w, http.StatusOK, result)
}

func (api *managementAPI) createUser(w http.ResponseWriter, r *http.Request) {
	var req models.CreateUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	if err := req.NormalizeName(); err != nil {
		writeUserError(w, err)
		return
	}
	if err := validateBirthDate(req.BirthDate); err != nil {
		writeUserError(w, err)
		return
	}
	if err := validateUserInput(req.Login, req.DepartmentID); err != nil {
		writeUserError(w, err)
		return
	}
	req.Login = strings.TrimSpace(req.Login)
	temporaryPassword := ""
	if req.Password == "" {
		password, err := security.GenerateTemporaryPassword()
		if err != nil {
			writeUserError(w, err)
			return
		}
		req.Password = password
		temporaryPassword = password
	}
	req.PasswordChangeRequired = true
	auth := authenticatedFromContext(r.Context())
	effect, err := userAuditEffect(auth.User, "user:"+uuid.NewString()+":create", "USER_CREATE", fmt.Sprintf("Создан пользователь «%s» (%s)", req.FullName(), req.Login))
	if err != nil {
		writeUserError(w, err)
		return
	}
	user, err := api.userCommands.CreateWithOutbox(req, []models.OutboxEvent{effect})
	if err != nil {
		writeUserError(w, err)
		return
	}
	result := dto.MapUser(user)
	if result == nil {
		writeUserError(w, errors.New("user store returned an empty create result"))
		return
	}
	if req.BirthDate != nil {
		result.BirthDate = *req.BirthDate
	}
	result.TemporaryPassword = temporaryPassword
	writeJSON(w, http.StatusCreated, result)
}

func (api *managementAPI) updateUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "validation_error", models.NewBadRequest("некорректный идентификатор пользователя"))
		return
	}
	var req models.UpdateUserRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	if err := req.NormalizeName(); err != nil {
		writeUserError(w, err)
		return
	}
	if err := validateBirthDate(req.BirthDate); err != nil {
		writeUserError(w, err)
		return
	}
	if err := validateUserInput(req.Login, req.DepartmentID); err != nil {
		writeUserError(w, err)
		return
	}
	req.Login = strings.TrimSpace(req.Login)
	req.ID = id.String()
	auth := authenticatedFromContext(r.Context())
	// Eligibility and department changes may affect control continuation and read roots.
	effect, err := userAuditEffect(auth.User, "user:"+req.ID+":update:"+uuid.NewString(), "USER_UPDATE", fmt.Sprintf("Обновлен пользователь «%s»", req.FullName()))
	if err != nil {
		writeUserError(w, err)
		return
	}
	user, err := api.userCommands.UpdateWithOutbox(req, []models.OutboxEvent{effect})
	if err != nil {
		writeUserError(w, activeAdministratorConflict(err))
		return
	}
	result := dto.MapUser(user)
	if result == nil {
		writeUserError(w, errors.New("user store returned an empty update result"))
		return
	}
	if req.BirthDate != nil {
		result.BirthDate = *req.BirthDate
	}
	writeJSON(w, http.StatusOK, result)
}

func validateBirthDate(value *string) error {
	if value == nil || *value == "" {
		return nil
	}
	date, err := time.ParseInLocation(time.DateOnly, *value, models.OrganizationLocation())
	if err != nil || date.Year() < 1 || date.After(time.Now()) {
		return models.NewBadRequest("Укажите корректную дату рождения не позднее сегодняшнего дня")
	}
	return nil
}

func validateUserInput(login, departmentID string) error {
	if strings.TrimSpace(login) == "" {
		return models.NewBadRequest("логин обязателен")
	}
	if departmentID != "" {
		if _, err := uuid.Parse(departmentID); err != nil {
			return models.NewBadRequest("некорректный идентификатор подразделения")
		}
	}
	return nil
}

func (api *managementAPI) resetUserPassword(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeAPIError(w, http.StatusBadRequest, "validation_error", models.NewBadRequest("некорректный идентификатор пользователя"))
		return
	}
	user, err := api.userCommands.GetByID(id)
	if err != nil {
		writeUserError(w, err)
		return
	}
	if user == nil {
		writeUserError(w, models.NewNotFound("пользователь не найден"))
		return
	}
	temporaryPassword, err := security.GenerateTemporaryPassword()
	if err != nil {
		writeUserError(w, err)
		return
	}
	targetName := user.FullName()
	if targetName == "" {
		targetName = user.Login
	}
	auth := authenticatedFromContext(r.Context())
	effect, err := userAuditEffect(auth.User, "user:"+id.String()+":password-reset:"+uuid.NewString(), "USER_PASSWORD_RESET", fmt.Sprintf("Сброшен пароль пользователя «%s»", targetName), id)
	if err != nil {
		writeUserError(w, err)
		return
	}
	if err := api.userCommands.ResetPasswordWithOutbox(id, temporaryPassword, []models.OutboxEvent{effect}); err != nil {
		writeUserError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resetPasswordResponse{TemporaryPassword: temporaryPassword})
}

func userAuditEffect(actor *models.User, key, action, details string, affected ...uuid.UUID) (models.OutboxEvent, error) {
	if actor == nil {
		return models.OutboxEvent{}, models.ErrUnauthorized
	}
	return servereffects.NewAdminAuditOutboxEvent(key, models.CreateAdminAuditLogRequest{
		UserID: actor.ID, UserName: actor.FullName(), Action: action, Details: details, AffectedUserIDs: affected,
	})
}

func activeAdministratorConflict(err error) error {
	if repository.IsActiveAdministratorInvariant(err) {
		return models.NewConflict("нельзя деактивировать или лишить права последнего активного администратора")
	}
	return err
}

func writeUserError(w http.ResponseWriter, err error) {
	if appErr, ok := models.AsAppError(err); ok {
		writeAPIError(w, appErr.StatusCode(), strings.ToLower(appErr.SafeKind()), err)
		return
	}
	var pqErr *pq.Error
	if errors.As(err, &pqErr) && pqErr.Code == "23505" {
		message := "запись с такими данными уже существует"
		if pqErr.Constraint == "users_login_key" {
			message = "пользователь с таким логином уже существует"
		}
		writeAPIError(w, http.StatusConflict, "conflict", models.NewConflictWrapped(message, err))
		return
	}
	if errors.As(err, &pqErr) && pqErr.Code == "23503" {
		switch pqErr.Constraint {
		case "outgoing_document_details_sender_signatory_fkey", "document_resolutions_resolution_author_fkey":
			writeAPIError(w, http.StatusConflict, "conflict", models.NewConflictWrapped("автор отсутствует в справочнике или используется в документе", err))
			return
		case "outgoing_document_details_recipient_org_id_addressee_fkey", "fk_incoming_signatory_contact":
			writeAPIError(w, http.StatusConflict, "conflict", models.NewConflictWrapped("подписант или адресат используется в документе", err))
			return
		case "outgoing_document_details_sender_executor_fkey":
			writeAPIError(w, http.StatusConflict, "conflict", models.NewConflictWrapped("исполнитель отсутствует в справочнике или используется в письме", err))
			return
		}
	}
	writeAPIError(w, http.StatusInternalServerError, "user_operation_failed", err)
}
