package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/stretchr/testify/require"
)

// This client records calls only; authorization and validation belong to server tests.
type userAdapterClient struct {
	method   string
	input    any
	err      error
	deadline time.Time
}

func (c *userAdapterClient) record(ctx context.Context, method string, input any) error {
	c.method = method
	c.input = input
	c.deadline, _ = ctx.Deadline()
	return c.err
}
func (c *userAdapterClient) ListUsers(ctx context.Context) ([]dto.User, error) {
	return []dto.User{{ID: "server-user"}}, c.record(ctx, "users", nil)
}
func (c *userAdapterClient) CreateUser(ctx context.Context, req models.CreateUserRequest) (*dto.User, error) {
	return &dto.User{ID: "server-user", TemporaryPassword: "server-password"}, c.record(ctx, "create", req)
}
func (c *userAdapterClient) UpdateUser(ctx context.Context, req models.UpdateUserRequest) (*dto.User, error) {
	return &dto.User{ID: "server-user"}, c.record(ctx, "update", req)
}
func (c *userAdapterClient) ResetUserPassword(ctx context.Context, id string) (string, error) {
	return "server-password", c.record(ctx, "reset", id)
}
func (c *userAdapterClient) GetUserAccessProfile(ctx context.Context, id string) (*models.UserDocumentAccessProfile, error) {
	return &models.UserDocumentAccessProfile{}, c.record(ctx, "access", id)
}
func (c *userAdapterClient) UpdateUserAccessProfile(ctx context.Context, req models.UpdateUserDocumentAccessRequest) error {
	return c.record(ctx, "update-access", req)
}
func (c *userAdapterClient) GetCurrentAccessSummary(ctx context.Context) (*dto.CurrentAccessSummary, error) {
	return &dto.CurrentAccessSummary{}, c.record(ctx, "summary", nil)
}

func TestUserAdaptersDelegateWithoutLocalBusinessRules(t *testing.T) {
	// Deliberately incomplete requests must reach the server unchanged.
	create := models.CreateUserRequest{Login: "new-user"}
	update := models.UpdateUserRequest{ID: "target", Login: "renamed"}
	access := models.UpdateUserDocumentAccessRequest{UserID: "target"}
	for _, tc := range []struct {
		name        string
		input, want any
		call        func(*userAdapterClient) (any, error)
	}{
		{"users", nil, []dto.User{{ID: "server-user"}}, func(c *userAdapterClient) (any, error) { return NewUserService(c).GetAllUsers() }},
		{"create", create, &dto.User{ID: "server-user", TemporaryPassword: "server-password"}, func(c *userAdapterClient) (any, error) { return NewUserService(c).CreateUser(create) }},
		{"update", update, &dto.User{ID: "server-user"}, func(c *userAdapterClient) (any, error) { return NewUserService(c).UpdateUser(update) }},
		{"reset", "target", "server-password", func(c *userAdapterClient) (any, error) { return NewUserService(c).ResetPassword("target") }},
		{"access", "target", &models.UserDocumentAccessProfile{}, func(c *userAdapterClient) (any, error) {
			return NewDocumentAccessAdminService(c).GetUserAccessProfile("target")
		}},
		{"update-access", access, nil, func(c *userAdapterClient) (any, error) {
			return nil, NewDocumentAccessAdminService(c).UpdateUserAccessProfile(access)
		}},
		{"summary", nil, &dto.CurrentAccessSummary{}, func(c *userAdapterClient) (any, error) { return NewDocumentKindService(c).GetCurrentAccessSummary() }},
		{"sections", []any{"search", "dept", 2}, &dto.SectionPage{}, func(c *userAdapterClient) (any, error) {
			return NewDocumentKindService(c).ListDocumentSections("search", "dept", 2)
		}},
		{"rebuild", dto.SectionRebuild{All: true}, &dto.SectionJob{}, func(c *userAdapterClient) (any, error) {
			return NewDocumentKindService(c).RebuildDocumentSections(dto.SectionRebuild{All: true})
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, serverErr := range []error{nil, models.ErrForbidden, models.ErrUnauthorized, errors.New("server unavailable")} {
				client := &userAdapterClient{err: serverErr}
				got, err := tc.call(client)
				if serverErr == nil {
					require.NoError(t, err)
					require.Equal(t, tc.want, got)
				} else {
					require.ErrorIs(t, err, serverErr)
				}
				require.Equal(t, tc.name, client.method)
				require.Equal(t, tc.input, client.input)
				require.WithinDuration(t, time.Now().Add(15*time.Second), client.deadline, time.Second)
			}
		})
	}
}
func (c *userAdapterClient) ListDocumentSections(ctx context.Context, s, d string, p int) (*dto.SectionPage, error) {
	return &dto.SectionPage{}, c.record(ctx, "sections", []any{s, d, p})
}
func (c *userAdapterClient) RebuildDocumentSections(ctx context.Context, r dto.SectionRebuild) (*dto.SectionJob, error) {
	return &dto.SectionJob{}, c.record(ctx, "rebuild", r)
}
