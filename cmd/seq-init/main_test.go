package main

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

type transport func(*http.Request) *http.Response

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r), nil }

func TestProvisionAndReuse(t *testing.T) {
	dir := t.TempDir()
	path, pass := dir+"/key", dir+"/password"
	require.NoError(t, os.WriteFile(pass, []byte("test password\n"), 0600))
	var token string
	var logins, creates int
	permissions := []string{"Read"}
	c := client{base: "http://seq/api/", http: &http.Client{Transport: transport(func(r *http.Request) *http.Response {
		status, data := 200, "[]"
		switch r.Method + " " + r.URL.Path {
		case "GET /api/apikeys/":
			if token != "" && token == r.Header.Get("X-Seq-ApiKey") {
				b, _ := json.Marshal([]apiKey{{Title: title, TokenPrefix: token[:4], AssignedPermissions: permissions}})
				data = string(b)
			} else if r.Header.Get("X-Seq-CsrfToken") != "test-csrf" {
				status = 401
			}
		case "POST /api/users/login":
			logins++
			data = `{"CsrfToken":"test-csrf"}`
		case "POST /api/apikeys/":
			creates++
			require.Equal(t, "test-csrf", r.Header.Get("X-Seq-CsrfToken"))
			var key apiKey
			require.NoError(t, json.NewDecoder(r.Body).Decode(&key))
			require.Equal(t, []string{"Read"}, key.AssignedPermissions)
			require.Equal(t, title, key.Title)
			saved, err := os.ReadFile(path)
			require.NoError(t, err)
			require.Equal(t, key.Token, string(saved))
			token = key.Token
			status = 201
		case "GET /api/events":
			require.Empty(t, r.Header.Get("X-Seq-CsrfToken"))
			require.Equal(t, token, r.Header.Get("X-Seq-ApiKey"))
		default:
			t.Fatal("unexpected Seq request")
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data))}
	})}}
	require.NoError(t, c.init(path, pass, -1))
	require.NoError(t, c.init(path, dir+"/missing", -1))
	permissions = append(permissions, "Write")
	require.ErrorContains(t, c.init(path, pass, -1), "only Read")
	require.Equal(t, 1, creates)
	require.Equal(t, 1, logins)
}

func TestAmbiguousPrefix(t *testing.T) {
	keys := []apiKey{{Title: title, TokenPrefix: "abcd", AssignedPermissions: []string{"Read"}}, {Title: "other", TokenPrefix: "abcd"}}
	require.ErrorContains(t, new(client).verify("abcdef", keys), "ambiguous")
}

func TestExistingReaderWithoutValidFile(t *testing.T) {
	for _, saved := range []string{"", "damaged"} {
		dir := t.TempDir()
		path, pass := dir+"/key", dir+"/password"
		require.NoError(t, os.WriteFile(pass, []byte("test"), 0600))
		if saved != "" {
			require.NoError(t, os.WriteFile(path, []byte(saved), 0600))
		}
		c := client{base: "http://seq/api/", http: &http.Client{Transport: transport(func(r *http.Request) *http.Response {
			status, data := 200, ""
			switch r.Method + " " + r.URL.Path {
			case "GET /api/apikeys/":
				if r.Header.Get("X-Seq-CsrfToken") == "" {
					status = 401
				} else {
					data = `[{"Title":"docflow-log-reader"}]`
				}
			case "POST /api/users/login":
				data = `{"CsrfToken":"test"}`
			default:
				t.Fatal("unexpected key creation")
			}
			return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(data))}
		})}}
		require.ErrorContains(t, c.init(path, pass, -1), "already exists")
	}
}
