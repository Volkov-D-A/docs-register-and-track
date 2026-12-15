package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
)

func TestDocumentCommentsIntegration(t *testing.T) {
	f := setupDocumentAPI(t)
	path := "/api/v1/documents/" + f.source.ID.String() + "/comments"
	body := `{"text":"  Проверено  "}`
	post := func(text, key string) *httptest.ResponseRecorder {
		return f.request(http.MethodPost, path, text, f.managerToken, key)
	}
	for _, invalid := range []string{"   ", `\u0000`, strings.Repeat("я", 4001), strings.Repeat("😀", 4001)} {
		require.Equal(t, http.StatusBadRequest, post(`{"text":"`+invalid+`"}`, uuid.NewString()).Code)
	}
	require.Equal(t, http.StatusBadRequest, post(body, "").Code)
	require.Equal(t, http.StatusBadRequest, post(body, "invalid").Code)
	require.Equal(t, http.StatusBadRequest, f.request(http.MethodGet, path+"?cursor=invalid", "", f.managerToken).Code)
	key := uuid.NewString()
	added := post(body, key)
	require.Equal(t, http.StatusCreated, added.Code, added.Body.String())
	var comment dto.DocumentComment
	require.NoError(t, json.Unmarshal(added.Body.Bytes(), &comment))
	require.Equal(t, "Проверено", comment.Text)
	require.Contains(t, comment.Author, "Links Manager")
	require.NotEmpty(t, comment.CreatedAt)
	retry := post(body, key)
	require.Equal(t, http.StatusCreated, retry.Code)
	require.JSONEq(t, added.Body.String(), retry.Body.String())
	require.Equal(t, http.StatusConflict, post(`{"text":"другое"}`, key).Code)
	require.Equal(t, http.StatusForbidden, f.request(http.MethodGet, path, "", f.outsiderToken).Code)
	require.Equal(t, http.StatusForbidden, f.request(http.MethodPost, path, body, f.outsiderToken, key).Code)
	_, err := f.db.Exec(`INSERT INTO document_permissions (kind_code, subject_type, subject_key, action, is_allowed)
 VALUES ('outgoing_letter', 'user', $1, 'control_deadlines', TRUE)`, f.outsiderID.String())
	require.NoError(t, err)
	require.Equal(t, http.StatusForbidden, f.request(http.MethodPost, path, body, f.outsiderToken, key).Code)
	list := f.request(http.MethodGet, path, "", f.outsiderToken)
	require.Equal(t, http.StatusOK, list.Code)
	require.JSONEq(t, `{"items":[`+added.Body.String()+`],"nextCursor":""}`, list.Body.String())
	require.JSONEq(t, `{"items":[],"nextCursor":""}`, f.request(http.MethodGet, "/api/v1/documents/"+f.target.ID.String()+"/comments", "", f.outsiderToken).Body.String())
	_, err = f.db.Exec(`UPDATE users SET last_name='Renamed' WHERE id=$1`, f.managerID)
	require.NoError(t, err)
	renamed := f.request(http.MethodGet, path, "", f.outsiderToken)
	require.Equal(t, http.StatusOK, renamed.Code)
	require.Contains(t, renamed.Body.String(), "Renamed User")
	require.Contains(t, renamed.Body.String(), comment.ID)

	second := post(body, uuid.NewString())
	require.Equal(t, http.StatusCreated, second.Code)
	require.NotContains(t, second.Body.String(), comment.ID)
	for _, letter := range []string{"я", "😀"} {
		require.Equal(t, http.StatusCreated, post(`{"text":"`+strings.Repeat(letter, 4000)+`"}`, uuid.NewString()).Code)
	}

	// Identical timestamps force cursor traversal to use the UUID tie-breaker.
	_, err = f.db.Exec(`INSERT INTO document_comments(document_id,author_id,body)
 SELECT $1,$2,repeat('<',4000) FROM generate_series(1,65)`, f.target.ID, f.managerID)
	require.NoError(t, err)
	cursor, previous := "", ""
	count, total := 0, 0
	for {
		response := f.request(http.MethodGet, "/api/v1/documents/"+f.target.ID.String()+"/comments?cursor="+cursor, "", f.managerToken)
		require.Equal(t, http.StatusOK, response.Code)
		require.Less(t, response.Body.Len(), 1<<20)
		total += response.Body.Len()
		var page dto.DocumentCommentPage
		require.NoError(t, json.Unmarshal(response.Body.Bytes(), &page))
		require.NotEmpty(t, page.Items)
		for _, item := range page.Items {
			if previous != "" {
				require.Less(t, item.ID, previous)
			}
			previous = item.ID
			count++
		}
		cursor = page.NextCursor
		if cursor == "" {
			break
		}
	}
	require.Equal(t, 65, count)
	require.Greater(t, total, 1<<20)
}
