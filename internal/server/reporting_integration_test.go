package server

import (
	"bytes"
	"compress/zlib"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"github.com/xuri/excelize/v2"

	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/security"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestReportsAuthenticatedAccessIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	admin, reporter, viewer := uuid.New(), uuid.New(), uuid.New()
	hash, err := security.HashPassword("ReportingPassw0rd!")
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,password_change_required) VALUES
		($1,'reports-admin',$4,'Reports','Admin',true,false),
		($2,'reports-user',$4,'Reports','User',true,false),
		($3,'reports-viewer',$4,'Reports','Viewer',true,false)`, admin, reporter, viewer, hash)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission,is_allowed) VALUES
		($1,'admin',true),($1,'full_reports',true),($2,'full_statistics',true)`, admin, reporter)
	require.NoError(t, err)
	const visibleName, hiddenName = "VisibleOrg", "HiddenOrg"
	nomenclature, visibleDoc, hiddenDoc, visibleOrg, hiddenOrg := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	_, err = db.Exec(`INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Letters','REP',2026,ARRAY['incoming_letter'])`, nomenclature)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO organizations(id,name) VALUES($1,$3),($2,$4)`, visibleOrg, hiddenOrg, visibleName, hiddenName)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by) VALUES
		($1,'incoming_letter',$3,'REP-1','2026-01-10','Письмо','Incoming',$4),
		($2,'outgoing_letter',$3,'REP-2','2026-01-11','Письмо','Outgoing',$4)`, visibleDoc, hiddenDoc, nomenclature, admin)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_correspondent_registrations(document_id,registration_number,registration_date,correspondent_org_id,position)
		VALUES($1,'REP-C','2026-01-10',$2,1)`, visibleDoc, visibleOrg)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO outgoing_document_details(document_id,sender_signatory,sender_executor,recipient_org_id,addressee)
		VALUES($1,NULL,NULL,$2,NULL)`, hiddenDoc, hiddenOrg)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES
		('incoming_letter','user',$1,'register'),('incoming_letter','user',$2,'register'),('outgoing_letter','user',$2,'register')`, reporter.String(), admin.String())
	require.NoError(t, err)
	api := newIntegrationManagementAPI(t, &App{db: db, cfg: validConfig()})
	login := func(name string) string {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(`{"login":"`+name+`","password":"ReportingPassw0rd!"}`))
		response := httptest.NewRecorder()
		api.Handler().ServeHTTP(response, request)
		require.Equal(t, http.StatusOK, response.Code, response.Body.String())
		var data struct {
			AccessToken string `json:"accessToken"`
		}
		require.NoError(t, json.NewDecoder(response.Body).Decode(&data))
		return data.AccessToken
	}
	request := func(token, path string) *httptest.ResponseRecorder {
		method := http.MethodPost
		if strings.Contains(path, "/filters") {
			method = http.MethodGet
		}
		r := httptest.NewRequest(method, path, strings.NewReader(`{"template":"organizations","startDate":"2026-01-01","endDate":"2026-01-31"}`))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		api.Handler().ServeHTTP(w, r)
		return w
	}
	require.Equal(t, http.StatusForbidden, request(login("reports-user"), "/api/v1/reports/run").Code)
	dept := uuid.New()
	_, err = db.Exec(`INSERT INTO departments(id,name) VALUES($1,'Reporters')`, dept)
	require.NoError(t, err)
	_, err = db.Exec(`UPDATE users SET department_id=$1,is_document_participant=(id=$2) WHERE id IN ($2,$3)`, dept, viewer, reporter)
	require.NoError(t, err)
	viewerToken := login("reports-viewer")
	require.Equal(t, http.StatusForbidden, request(viewerToken, "/api/v1/reports/export/pdf?scope=all").Code)
	require.Equal(t, http.StatusBadRequest, request(viewerToken, "/api/v1/reports/run?scope=unknown").Code)
	readReport := func(token string) models.ReportResult {
		t.Helper()
		run := request(token, "/api/v1/reports/run")
		require.Equal(t, http.StatusOK, run.Code, run.Body.String())
		var result models.ReportResult
		require.NoError(t, json.NewDecoder(run.Body).Decode(&result))
		return result
	}
	adminToken := login("reports-admin")
	api.reportExports.Store(2)
	require.Equal(t, http.StatusForbidden, request(viewerToken, "/api/v1/reports/export/pdf?scope=all").Code)
	busy := request(adminToken, "/api/v1/reports/export/pdf?scope=all")
	require.Equal(t, http.StatusServiceUnavailable, busy.Code)
	require.Contains(t, busy.Body.String(), "report_export_busy")
	require.EqualValues(t, 2, api.reportExports.Load())
	api.reportExports.Store(0)
	result := readReport(adminToken)
	require.Contains(t, result.Filters, "вся организация")
	require.Equal(t, 2, result.Summary.UniqueDocuments)
	require.Len(t, result.Rows, 2)
	require.Equal(t, hiddenName, result.Rows[0].Name)
	require.Equal(t, visibleName, result.Rows[1].Name)

	checkViewer := func(visible bool) {
		t.Helper()
		run := readReport(viewerToken)
		wantCount := 0
		if visible {
			wantCount = 1
		}
		require.Equal(t, wantCount, run.Summary.UniqueDocuments)
		require.Len(t, run.Rows, wantCount)
		if visible {
			require.Equal(t, visibleName, run.Rows[0].Name)
			require.Equal(t, 1, run.Rows[0].Incoming)
		}

		xlsx := request(viewerToken, "/api/v1/reports/export/xlsx")
		require.Equal(t, http.StatusOK, xlsx.Code)
		workbook, err := excelize.OpenReader(xlsx.Body)
		require.NoError(t, err)
		defer workbook.Close()
		rows, err := workbook.GetRows("Отчёт")
		require.NoError(t, err)
		require.Len(t, rows, 7+wantCount)
		if visible {
			require.Equal(t, []string{visibleName, "1", "0"}, rows[7])
		}

		pdf := request(viewerToken, "/api/v1/reports/export/pdf")
		require.Equal(t, http.StatusOK, pdf.Code)
		page := reportPDFPageContent(t, pdf.Body.Bytes())
		require.NotContains(t, page, pdfTextLiteral(hiddenName))
		if visible {
			require.Contains(t, page, pdfTextLiteral(visibleName))
		} else {
			require.NotContains(t, page, pdfTextLiteral(visibleName))
		}
	}
	checkViewer(true)
	_, err = db.Exec(`INSERT INTO user_system_permissions(user_id,permission) VALUES($1,'full_reports')`, viewer)
	require.NoError(t, err)
	require.Equal(t, 1, readReport(viewerToken).Summary.UniqueDocuments)
	for _, path := range []string{"/api/v1/reports/filters", "/api/v1/reports/run", "/api/v1/reports/export/xlsx"} {
		require.Equal(t, http.StatusForbidden, request(adminToken, path+"?scope=department").Code)
		require.Equal(t, http.StatusOK, request(viewerToken, path+"?scope=department").Code)
		full := request(viewerToken, path+"?scope=all")
		require.Equal(t, http.StatusOK, full.Code)
		if strings.Contains(path, "export") {
			workbook, err := excelize.OpenReader(full.Body)
			require.NoError(t, err)
			rows, err := workbook.GetRows("Отчёт")
			require.NoError(t, err)
			require.NoError(t, workbook.Close())
			require.Contains(t, rows[4][0], "вся организация")
			require.Equal(t, hiddenName, rows[7][0])
			require.Equal(t, visibleName, rows[8][0])
		} else {
			require.Contains(t, full.Body.String(), hiddenName)
		}
	}
	pdf := request(viewerToken, "/api/v1/reports/export/pdf?scope=all")
	require.Equal(t, http.StatusOK, pdf.Code)
	page := reportPDFPageContent(t, pdf.Body.Bytes())
	require.Contains(t, page, pdfTextLiteral(hiddenName))
	require.Contains(t, page, pdfTextLiteral(visibleName))
	require.Contains(t, page, strings.TrimSuffix(strings.TrimPrefix(pdfTextLiteral("вся организация"), "("), ")Tj"))
	_, err = db.Exec(`DELETE FROM user_system_permissions WHERE permission='full_reports'`)
	require.NoError(t, err)
	for _, path := range []string{"/api/v1/reports/filters", "/api/v1/reports/run", "/api/v1/reports/export/xlsx"} {
		require.Equal(t, http.StatusForbidden, request(adminToken, path).Code)
		require.Equal(t, http.StatusForbidden, request(viewerToken, path+"?scope=all").Code)
	}
	_, err = db.Exec(`UPDATE users SET is_active=false WHERE id=$1`, reporter)
	require.NoError(t, err)
	checkViewer(false)
	_, err = db.Exec(`UPDATE users SET is_active=true WHERE id=$1`, reporter)
	require.NoError(t, err)
	_, err = db.Exec(`DELETE FROM document_permissions WHERE kind_code='incoming_letter' AND subject_type='user' AND subject_key=$1 AND action='register'`, reporter.String())
	require.NoError(t, err)
	checkViewer(false)
	require.Equal(t, http.StatusUnauthorized, request("", "/api/v1/reports/run").Code)
	require.Equal(t, http.StatusUnauthorized, request("", "/api/v1/reports/export/xlsx").Code)
	spoof := httptest.NewRequest(http.MethodPost, "/api/v1/reports/run", strings.NewReader(`{"template":"organizations","startDate":"2026-01-01","endDate":"2026-01-31","accessScope":{"restricted":false}}`))
	spoof.Header.Set("Authorization", "Bearer "+viewerToken)
	response := httptest.NewRecorder()
	api.Handler().ServeHTTP(response, spoof)
	require.Equal(t, http.StatusBadRequest, response.Code)
	system := httptest.NewRequest(http.MethodGet, "/api/v1/statistics/system", nil)
	system.Header.Set("Authorization", "Bearer "+viewerToken)
	response = httptest.NewRecorder()
	api.Handler().ServeHTTP(response, system)
	require.Equal(t, http.StatusForbidden, response.Code)
	for _, path := range []string{"/api/v1/statistics/assignments", "/api/v1/statistics/assignments/filters"} {
		old := httptest.NewRequest(http.MethodGet, path, nil)
		old.Header.Set("Authorization", "Bearer "+viewerToken)
		response = httptest.NewRecorder()
		api.Handler().ServeHTTP(response, old)
		require.Equal(t, http.StatusNotFound, response.Code)
	}

}

// The fixture fits on one page. gofpdf writes its compressed content stream
// before the embedded font streams.
func reportPDFPageContent(t *testing.T, data []byte) string {
	t.Helper()
	require.True(t, bytes.HasPrefix(data, []byte("%PDF-")))
	page, _ := nextReportPDFPage(t, data)
	return page
}

// gofpdf emits one compressed stream per page before the font streams.
func nextReportPDFPage(t *testing.T, data []byte) (string, []byte) {
	t.Helper()
	_, stream, found := bytes.Cut(data, []byte("\nstream\n"))
	require.True(t, found, "PDF page stream missing")
	source := bytes.NewReader(stream)
	reader, err := zlib.NewReader(source)
	require.NoError(t, err)
	defer reader.Close()
	content, err := io.ReadAll(reader)
	require.NoError(t, err)
	return string(content), stream[len(stream)-source.Len():]
}

// The fixture labels contain only letters and need no PDF literal escaping.
func pdfTextLiteral(label string) string {
	var encoded bytes.Buffer
	encoded.WriteByte('(')
	for _, unit := range utf16.Encode([]rune(label)) {
		encoded.WriteByte(byte(unit >> 8))
		encoded.WriteByte(byte(unit))
	}
	encoded.WriteString(")Tj")
	return encoded.String()
}
