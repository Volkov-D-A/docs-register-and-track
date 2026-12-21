// Command seq-init provisions the private Seq reader credential for Compose.
package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	title   = "docflow-log-reader"
	keyPath = "/var/lib/docflow/seq/read-key"
)

type client struct {
	base string
	http *http.Client
	csrf string
}

type apiKey struct {
	Title               string
	Token               string `json:",omitempty"`
	TokenPrefix         string `json:",omitempty"`
	AssignedPermissions []string
}

func main() {
	if enabled, err := strconv.ParseBool(os.Getenv("SEQ_ENABLED")); err == nil && !enabled {
		return
	}
	jar, _ := cookiejar.New(nil)
	c := client{base: "http://seq:80/api/", http: &http.Client{Timeout: 5 * time.Second, Jar: jar, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
	if err := c.init(keyPath, "/run/secrets/seq_admin_password", 65532); err != nil {
		fmt.Fprintln(os.Stderr, "seq-init:", err)
		os.Exit(1)
	}
	fmt.Println("Seq read key ready")
}

// Never include request or response data in errors. Both can contain secrets.
func (c *client) call(path, token string, body, out any) (int, error) {
	method := http.MethodGet
	var data []byte
	if body != nil {
		method = http.MethodPost
		var err error
		data, err = json.Marshal(body)
		if err != nil {
			return 0, errors.New("cannot encode request")
		}
	}
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader(data))
	if err != nil {
		return 0, errors.New("invalid Seq endpoint")
	}
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("X-Seq-ApiKey", token)
	}
	if c.csrf != "" {
		req.Header.Set("X-Seq-CsrfToken", c.csrf)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, errors.New("Seq unavailable")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("%s returned HTTP %d", path, resp.StatusCode)
	}
	if out != nil && json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(out) != nil {
		return resp.StatusCode, errors.New("invalid Seq response")
	}
	return resp.StatusCode, nil
}

func (c *client) init(path, passwordPath string, uid int) error {
	saved, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	token := strings.TrimSpace(string(saved))
	var keys []apiKey
	deadline := time.Now().Add(90 * time.Second)
	for {
		status, err := c.call("apikeys/", token, nil, &keys)
		if status == 200 && err != nil {
			return err
		}
		if status == 200 && token != "" {
			return c.verify(token, keys)
		}
		if status == 401 || status == 403 {
			break
		}
		if status == 200 {
			return errors.New("Seq allows anonymous access; enable authentication")
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("waiting for Seq: %w", err)
		}
		time.Sleep(2 * time.Second)
	}
	password, err := os.ReadFile(passwordPath)
	if err != nil {
		return err
	}
	var session struct{ CsrfToken string }
	login := map[string]string{"Username": os.Getenv("SEQ_ADMIN_USERNAME"), "Password": strings.TrimRight(string(password), "\r\n")}
	if _, err = c.call("users/login", "", login, &session); err != nil {
		return fmt.Errorf("check Seq administrator credentials: %w", err)
	}
	if session.CsrfToken == "" {
		return errors.New("missing Seq CSRF token")
	}
	c.csrf = session.CsrfToken
	if _, err = c.call("apikeys/", "", nil, &keys); err != nil {
		return err
	}
	for _, k := range keys {
		if k.Title == title {
			return errors.New("docflow-log-reader already exists but its file is missing or invalid; restore the key volume or revoke the old key")
		}
	}
	var raw [32]byte
	rand.Read(raw[:])
	token = hex.EncodeToString(raw[:])
	// Persist before POST so even a lost creation response is recoverable.
	if err = saveKey(path, token, uid); err != nil {
		return err
	}
	key := apiKey{Title: title, Token: token, AssignedPermissions: []string{"Read"}}
	if _, err = c.call("apikeys/", "", key, nil); err != nil {
		return err
	}
	// Verify without any administrator session.
	c.http.Jar = nil
	c.csrf = ""
	keys = nil
	if _, err = c.call("apikeys/", token, nil, &keys); err != nil {
		return err
	}
	return c.verify(token, keys)
}

func (c *client) verify(token string, keys []apiKey) error {
	var match *apiKey
	for i, k := range keys {
		if k.TokenPrefix == "" || !strings.HasPrefix(token, k.TokenPrefix) {
			continue
		}
		if match != nil {
			return errors.New("ambiguous Seq key prefix")
		}
		match = &keys[i]
	}
	if match == nil || match.Title != title || len(match.AssignedPermissions) != 1 || match.AssignedPermissions[0] != "Read" {
		return errors.New("expected docflow-log-reader with only Read permission")
	}
	_, err := c.call("events?count=1", token, nil, nil)
	return err
}

func saveKey(path, token string, uid int) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".read-key-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	_, err = f.WriteString(token)
	if err == nil {
		err = f.Chmod(0400)
	}
	if err == nil && uid >= 0 {
		err = f.Chown(uid, uid)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, path)
}
