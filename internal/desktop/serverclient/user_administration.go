package serverclient

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type UserAccessClient interface {
	GetUserAccessProfile(context.Context, string) (*models.UserDocumentAccessProfile, error)
	UpdateUserAccessProfile(context.Context, models.UpdateUserDocumentAccessRequest) error
}

type DepartmentClient interface {
	ListDepartments(context.Context) ([]dto.Department, error)
	CreateDepartment(context.Context, string, []string) (*dto.Department, error)
	UpdateDepartment(context.Context, string, string, []string) (*dto.Department, error)
	DeleteDepartment(context.Context, string) error
}

type CurrentAccessClient interface {
	ListDocumentSections(context.Context, string, string, int) (*dto.SectionPage, error)
	RebuildDocumentSections(context.Context, dto.SectionRebuild) (*dto.SectionJob, error)
	GetCurrentAccessSummary(context.Context) (*dto.CurrentAccessSummary, error)
}

func (c *Client) GetUserAccessProfile(ctx context.Context, userID string) (*models.UserDocumentAccessProfile, error) {
	if userID == "" {
		return nil, models.NewBadRequest("идентификатор пользователя обязателен")
	}
	var result models.UserDocumentAccessProfile
	path := "/api/v1/users/" + url.PathEscape(userID) + "/access-profile"
	if err := c.doUserRequest(ctx, http.MethodGet, path, nil, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) UpdateUserAccessProfile(ctx context.Context, input models.UpdateUserDocumentAccessRequest) error {
	if input.UserID == "" {
		return models.NewBadRequest("идентификатор пользователя обязателен")
	}
	path := "/api/v1/users/" + url.PathEscape(input.UserID) + "/access-profile"
	return c.doUserRequest(ctx, http.MethodPut, path, input, http.StatusNoContent, nil)
}

func (c *Client) ListDepartments(ctx context.Context) ([]dto.Department, error) {
	var result []dto.Department
	if err := c.doUserRequest(ctx, http.MethodGet, "/api/v1/departments", nil, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return result, nil
}

func (c *Client) CreateDepartment(ctx context.Context, name string, nomenclatureIDs []string) (*dto.Department, error) {
	var result dto.Department
	body := struct {
		Name            string   `json:"name"`
		NomenclatureIDs []string `json:"nomenclatureIds"`
	}{Name: name, NomenclatureIDs: nomenclatureIDs}
	if err := c.doUserRequest(ctx, http.MethodPost, "/api/v1/departments", body, http.StatusCreated, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) UpdateDepartment(ctx context.Context, id, name string, nomenclatureIDs []string) (*dto.Department, error) {
	if _, err := uuid.Parse(id); err != nil {
		return nil, models.NewBadRequestWrapped("неверный ID отдела", err)
	}
	var result dto.Department
	body := struct {
		Name            string   `json:"name"`
		NomenclatureIDs []string `json:"nomenclatureIds"`
	}{Name: name, NomenclatureIDs: nomenclatureIDs}
	path := "/api/v1/departments/" + url.PathEscape(id)
	if err := c.doUserRequest(ctx, http.MethodPatch, path, body, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) DeleteDepartment(ctx context.Context, id string) error {
	if _, err := uuid.Parse(id); err != nil {
		return models.NewBadRequestWrapped("неверный ID отдела", err)
	}
	path := "/api/v1/departments/" + url.PathEscape(id)
	return c.doUserRequest(ctx, http.MethodDelete, path, nil, http.StatusNoContent, nil)
}

func (c *Client) GetCurrentAccessSummary(ctx context.Context) (*dto.CurrentAccessSummary, error) {
	var result dto.CurrentAccessSummary
	if err := c.doUserRequest(ctx, http.MethodGet, "/api/v1/access/current", nil, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) ListDocumentSections(ctx context.Context, search, department string, page int) (*dto.SectionPage, error) {
	params := url.Values{"search": {search}, "department": {department}, "page": {strconv.Itoa(page)}}
	var result dto.SectionPage
	if err := c.doUserRequest(ctx, http.MethodGet, "/api/v1/admin/document-sections?"+params.Encode(), nil, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
func (c *Client) RebuildDocumentSections(ctx context.Context, req dto.SectionRebuild) (*dto.SectionJob, error) {
	var result dto.SectionJob
	if err := c.doUserRequest(ctx, http.MethodPost, "/api/v1/admin/document-sections/rebuilds", req, http.StatusAccepted, &result); err != nil {
		return nil, err
	}
	return &result, nil
}
