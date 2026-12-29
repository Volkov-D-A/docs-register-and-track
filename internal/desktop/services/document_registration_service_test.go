package services

import (
	"context"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/operations"
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/stretchr/testify/require"
)

type documentCommandClientStub struct {
	call func(context.Context, string, any) (any, error)
}

func (c documentCommandClientStub) RegisterDocument(ctx context.Context, kind string, req any) (any, error) {
	return c.call(ctx, kind, req)
}
func (c documentCommandClientStub) UpdateDocument(ctx context.Context, kind string, req any) (any, error) {
	return c.call(ctx, kind, req)
}
func (c documentCommandClientStub) CreateAdminDocumentDraft(ctx context.Context, kind string, req dto.AdminDraftCreateRequest) (any, error) {
	return c.call(ctx, kind, req)
}

func TestDocumentRegistrationServiceHTTPCommands(t *testing.T) {
	const key = "11111111-1111-4111-8111-111111111111"
	for _, operation := range []string{"register", "update", "draft"} {
		t.Run(operation, func(t *testing.T) {
			for _, serverErr := range []error{nil, models.ErrForbidden} {
				lifecycle := operations.NewLifecycle(time.Second)
				calls := 0
				client := documentCommandClientStub{call: func(ctx context.Context, kind string, req any) (any, error) {
					calls++
					require.NoError(t, ctx.Err())
					_, deadline := ctx.Deadline()
					require.True(t, deadline)
					require.Equal(t, "incoming_letter", kind)
					switch operation {
					case "register":
						require.Equal(t, dto.IncomingLetterRegisterRequest{Content: "test", IdempotencyKey: key}, req)
					case "update":
						require.Equal(t, dto.IncomingLetterUpdateRequest{ID: "doc-id", EditToken: "nonce", EditVersion: 5, IdempotencyKey: key}, req)
					case "draft":
						require.Equal(t, dto.AdminDraftCreateRequest{IdempotencyKey: key}, req)
					}
					if serverErr != nil {
						return nil, serverErr
					}
					return "result", nil
				}}
				service := NewDocumentRegistrationService(client, lifecycle)
				invoke := func() (any, error) {
					switch operation {
					case "register":
						return service.Register("incoming_letter", map[string]any{"content": "test", "idempotencyKey": key})
					case "update":
						return service.Update("incoming_letter", map[string]any{"id": "doc-id", "editToken": "nonce", "editVersion": 5, "idempotencyKey": key})
					default:
						return service.CreateAdminDraft("incoming_letter", dto.AdminDraftCreateRequest{IdempotencyKey: key})
					}
				}
				result, err := invoke()
				require.ErrorIs(t, err, serverErr)
				if serverErr == nil {
					require.Equal(t, "result", result)
				}
				require.Equal(t, 1, calls)
				require.NoError(t, lifecycle.Shutdown(context.Background()))
				_, err = invoke()
				require.ErrorIs(t, err, context.Canceled)
				require.Equal(t, 1, calls)
			}
		})
	}
}

func TestDocumentRegistrationServiceRejectsInvalidPayload(t *testing.T) {
	service := NewDocumentRegistrationService(documentCommandClientStub{call: func(context.Context, string, any) (any, error) {
		t.Fatal("invalid payload reached HTTP client")
		return nil, nil
	}}, nil)
	_, err := service.Register("incoming_letter", map[string]any{"unknownField": true})
	require.Error(t, err)
	_, err = service.Update("incoming_letter", map[string]any{"unknownField": true})
	require.Error(t, err)
}

func TestDocumentRegistrationServiceRequiresClient(t *testing.T) {
	service := NewDocumentRegistrationService(nil, nil)
	_, err := service.Register("incoming_letter", nil)
	require.Error(t, err)
	_, err = service.Update("incoming_letter", nil)
	require.Error(t, err)
	_, err = service.CreateAdminDraft("incoming_letter", dto.AdminDraftCreateRequest{})
	require.Error(t, err)
}

func TestDocumentRegistrationServiceShutdownCancelsInFlightCommand(t *testing.T) {
	lifecycle := operations.NewLifecycle(time.Second)
	started := make(chan struct{})
	finished := make(chan error, 1)
	client := documentCommandClientStub{call: func(ctx context.Context, _ string, _ any) (any, error) {
		close(started)
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	service := NewDocumentRegistrationService(client, lifecycle)
	go func() {
		_, err := service.Register("incoming_letter", dto.IncomingLetterRegisterRequest{})
		finished <- err
	}()
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, lifecycle.Shutdown(ctx))
	require.ErrorIs(t, <-finished, context.Canceled)
}

func (c documentCommandClientStub) DocumentEdit(ctx context.Context, req dto.DocumentEditRequest) (dto.DocumentEditResult, error) {
	_, err := c.call(ctx, "edit", req)
	return dto.DocumentEditResult{}, err
}
