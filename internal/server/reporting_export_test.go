package server

import (
	"encoding/hex"
	"io"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

func TestReportExportRejectsFormatBeforeReportQuery(t *testing.T) {
	api := &managementAPI{}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/reports/export/csv", strings.NewReader(`{}`))
	req.SetPathValue("format", "csv")
	res := httptest.NewRecorder()
	api.exportReport(res, req)
	require.Equal(t, http.StatusBadRequest, res.Code)
	require.Contains(t, res.Body.String(), "неизвестный формат отчёта")
}

func TestReportRenderersRespectOutputLimit(t *testing.T) {
	for name, render := range map[string]func(io.Writer, *models.ReportResult) error{"pdf": reportPDF, "xlsx": reportXLSX} {
		t.Run(name, func(t *testing.T) {
			out := &reportExportBuffer{limit: 100}
			require.ErrorContains(t, render(out, &models.ReportResult{Template: "organizations"}), "отчёт превышает 50 МБ")
			require.LessOrEqual(t, out.Len(), out.limit)
		})
	}
}

func BenchmarkReportExportParallel(b *testing.B) {
	const rows = 10_000
	result := &models.ReportResult{Template: "organizations", Rows: make([]models.ReportRow, rows)}
	random := rand.New(rand.NewSource(1))
	for i := range result.Rows {
		var name [127]byte
		_, _ = random.Read(name[:])
		result.Rows[i] = models.ReportRow{Name: hex.EncodeToString(name[:]), Incoming: 1}
	}
	b.ReportAllocs()
	for range b.N {
		pdf := make(chan error, 1)
		go func() { pdf <- reportPDF(&reportExportBuffer{limit: maxReportExportBytes}, result) }()
		require.NoError(b, reportXLSX(&reportExportBuffer{limit: maxReportExportBytes}, result))
		require.NoError(b, <-pdf)
	}
}

func TestReportSummarySeparatesControlsAndDocuments(t *testing.T) {
	for _, template := range []string{"department_load", "execution_time", "overdue_rate"} {
		result := &models.ReportResult{
			Template: template,
			Summary:  models.ReportSummary{Count: 3, UniqueDocuments: 2},
		}
		summary := reportSummaryText(result)
		require.Contains(t, summary, "3", template)
		require.Contains(t, summary, "уникальных документов 2", template)
	}
}
