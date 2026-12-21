package serverclient

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func sessionResponse(status int, body string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(body))}
}
func sessionTestClient(t *testing.T) *Client {
	t.Helper()
	c, err := New("https://server.test")
	require.NoError(t, err)
	c.token = "old-token"
	c.sessionUserID = "old-user"
	c.sessionRevision = 1
	return c
}
func loginResponseBody() string {
	return `{"accessToken":"new-token","user":{"id":"new-user","login":"new-user"}}`
}

func TestBearerUnauthorizedEndsSessionAcrossAllRequestPaths(t *testing.T) {
	operations := map[string]func(*Client) error{
		"me":             func(c *Client) error { _, err := c.Me(context.Background()); return err },
		"report-filters": func(c *Client) error { _, err := c.GetReportFilters(context.Background(), "department"); return err },
		"report-run": func(c *Client) error {
			_, err := c.RunReport(context.Background(), models.ReportRequest{}, "department")
			return err
		},
		"report-export": func(c *Client) error {
			_, _, err := c.ExportReport(context.Background(), models.ReportRequest{}, "xlsx", "department")
			return err
		},
		"update": func(c *Client) error {
			_, err := c.UpdateProfile(context.Background(), models.UpdateProfileRequest{})
			return err
		},
		"change-password": func(c *Client) error { return c.ChangePassword(context.Background(), "old", "new") },
	}
	for name, operation := range operations {
		for _, body := range []string{`{"code":"session_invalid"}`, "proxy unauthorized response"} {
			t.Run(name+"/"+body, func(t *testing.T) {
				c := sessionTestClient(t)
				var calls, notifications int
				c.SetSessionEndedHandler(func(state SessionState) {
					notifications++
					assert.Equal(t, uint64(2), state.Revision)
					assert.False(t, state.Authenticated)
					assert.Empty(t, state.UserID)
					assert.Equal(t, "session_invalid", state.Reason)
					assert.Equal(t, state, c.SessionState(), "callback must run outside token mutex")
				})
				c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
					if strings.HasPrefix(req.URL.Path, "/api/v1/reports/") {
						assert.Equal(t, "department", req.URL.Query().Get("scope"))
					}
					calls++
					return sessionResponse(http.StatusUnauthorized, body), nil
				})
				require.ErrorIs(t, operation(c), models.ErrUnauthorized)
				require.ErrorIs(t, operation(c), models.ErrUnauthorized)
				assert.Equal(t, 1, calls, "no retries and no requests with the invalid token")
				assert.Equal(t, 1, notifications)
			})
		}
	}
}

func awaitSessionTest[T any](t *testing.T, result <-chan T) T {
	t.Helper()
	select {
	case value := <-result:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for session test")
		var zero T
		return zero
	}
}

func TestConcurrentUnauthorizedNotifiesOnce(t *testing.T) {
	c := sessionTestClient(t)
	const count = 8
	entered := make(chan struct{}, count)
	release := make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var notifications atomic.Int32
	c.SetSessionEndedHandler(func(SessionState) { notifications.Add(1) })
	c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		entered <- struct{}{}
		select {
		case <-release:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		return sessionResponse(http.StatusUnauthorized, ""), nil
	})
	errs := make(chan error, count)
	for i := 0; i < count; i++ {
		go func() { _, err := c.Me(ctx); errs <- err }()
	}
	for range count {
		awaitSessionTest(t, entered)
	}
	close(release)
	for i := 0; i < count; i++ {
		require.ErrorIs(t, awaitSessionTest(t, errs), models.ErrUnauthorized)
	}
	assert.EqualValues(t, 1, notifications.Load())
	assert.False(t, c.SessionState().Authenticated)
}

func TestOldResponseCannotInvalidateNewLogin(t *testing.T) {
	for _, status := range []int{http.StatusUnauthorized, http.StatusOK} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := sessionTestClient(t)
			entered, release := make(chan struct{}), make(chan struct{})
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			var notifications atomic.Int32
			c.SetSessionEndedHandler(func(SessionState) { notifications.Add(1) })
			c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
				if req.URL.Path == "/api/v1/auth/login" {
					return sessionResponse(http.StatusOK, loginResponseBody()), nil
				}
				close(entered)
				select {
				case <-release:
				case <-req.Context().Done():
					return nil, req.Context().Err()
				}
				return sessionResponse(status, `{"id":"old-user"}`), nil
			})
			result := make(chan error, 1)
			go func() { _, err := c.Me(ctx); result <- err }()
			awaitSessionTest(t, entered)
			_, err := c.Login(ctx, "new-user", "password")
			require.NoError(t, err)
			close(release)
			require.ErrorIs(t, awaitSessionTest(t, result), models.ErrUnauthorized)
			assert.Equal(t, "new-user", c.SessionState().UserID)
			assert.True(t, c.SessionState().Authenticated)
			assert.Zero(t, notifications.Load())
		})
	}
}

func TestSlowLogoutCannotEraseNewLogin(t *testing.T) {
	c := sessionTestClient(t)
	entered, release := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/api/v1/auth/login" {
			return sessionResponse(http.StatusOK, loginResponseBody()), nil
		}
		assert.Equal(t, "Bearer old-token", req.Header.Get("Authorization"))
		close(entered)
		select {
		case <-release:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		return sessionResponse(http.StatusUnauthorized, ""), nil
	})
	done := make(chan error, 1)
	go func() { done <- c.Logout(ctx) }()
	awaitSessionTest(t, entered)
	assert.False(t, c.SessionState().Authenticated)
	_, err := c.Login(ctx, "new-user", "password")
	require.NoError(t, err)
	close(release)
	awaitSessionTest(t, done)
	assert.True(t, c.SessionState().Authenticated)
	assert.Equal(t, "new-user", c.SessionState().UserID)
}

func TestLogoutDiscardsPendingLogin(t *testing.T) {
	c := sessionTestClient(t)
	c.token = ""
	entered, release := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		close(entered)
		select {
		case <-release:
		case <-req.Context().Done():
			return nil, req.Context().Err()
		}
		return sessionResponse(http.StatusOK, loginResponseBody()), nil
	})
	done := make(chan error, 1)
	go func() { _, err := c.Login(ctx, "user", "pass"); done <- err }()
	awaitSessionTest(t, entered)
	require.NoError(t, c.Logout(ctx))
	close(release)
	require.ErrorIs(t, awaitSessionTest(t, done), models.ErrUnauthorized)
	assert.False(t, c.SessionState().Authenticated)
}

func TestNonSessionFailuresKeepSession(t *testing.T) {
	for _, status := range []int{http.StatusForbidden, http.StatusServiceUnavailable, http.StatusInternalServerError, 0} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := sessionTestClient(t)
			c.SetSessionEndedHandler(func(SessionState) { t.Error("unexpected session invalidation") })
			c.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
				if status == 0 {
					return nil, errors.New("network unavailable")
				}
				return sessionResponse(status, `{}`), nil
			})
			_, err := c.Me(context.Background())
			require.Error(t, err)
			assert.True(t, c.SessionState().Authenticated)
		})
	}
	c := sessionTestClient(t)
	c.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) {
		return sessionResponse(http.StatusUnauthorized, `{"code":"invalid_credentials"}`), nil
	})
	_, err := c.Login(context.Background(), "wrong", "wrong")
	require.Error(t, err)
	_, err = c.Apply(context.Background(), "admin", "wrong")
	require.Error(t, err)
	assert.True(t, c.SessionState().Authenticated)
}

func TestPasswordChangeTransportFailureEndsSession(t *testing.T) {
	c := sessionTestClient(t)
	var notifications int
	c.SetSessionEndedHandler(func(SessionState) { notifications++ })
	c.http.Transport = roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, errors.New("connection lost after commit") })
	require.Error(t, c.ChangePassword(context.Background(), "old", "new"))
	assert.False(t, c.SessionState().Authenticated)
	assert.Equal(t, 1, notifications)
}

func TestSessionEndCancelsInFlightRequest(t *testing.T) {
	c := sessionTestClient(t)
	c.sessionContext, c.sessionCancel = context.WithCancel(context.Background())
	defer c.sessionCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	entered := make(chan struct{})
	requestCancelled := make(chan error, 1)
	c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/api/v1/auth/me" {
			close(entered)
			<-req.Context().Done()
			requestCancelled <- req.Context().Err()
			return nil, req.Context().Err()
		}
		return sessionResponse(http.StatusUnauthorized, ""), nil
	})
	done := make(chan error, 1)
	go func() { _, err := c.Me(ctx); done <- err }()
	awaitSessionTest(t, entered)
	_, err := c.GetReportFilters(ctx, "department")
	require.ErrorIs(t, err, models.ErrUnauthorized)
	require.ErrorIs(t, awaitSessionTest(t, requestCancelled), context.Canceled)
	require.ErrorIs(t, awaitSessionTest(t, done), models.ErrUnauthorized)
}

func TestSessionEndRejectsAnAlreadyOpenedDownload(t *testing.T) {
	c := sessionTestClient(t)
	c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/api/v1/auth/me" {
			return sessionResponse(http.StatusUnauthorized, ""), nil
		}
		resp := sessionResponse(http.StatusOK, "secret")
		resp.Header.Set("Content-Disposition", `attachment; filename="a.txt"`)
		resp.ContentLength = 6
		return resp, nil
	})
	_, body, err := c.ExportReport(context.Background(), models.ReportRequest{}, "xlsx", "department")
	require.NoError(t, err)
	defer body.Close()
	_, err = c.Me(context.Background())
	require.ErrorIs(t, err, models.ErrUnauthorized)
	data, err := io.ReadAll(body)
	require.ErrorIs(t, err, models.ErrUnauthorized)
	assert.Empty(t, data)
}
