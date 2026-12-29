package server

import (
	"bytes"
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

func largeReportFixture() *models.ReportResult {
	const rows = 10_000
	result := &models.ReportResult{Template: "organizations", Rows: make([]models.ReportRow, rows)}
	random := rand.New(rand.NewSource(1))
	for i := range result.Rows {
		var name [127]byte
		_, _ = random.Read(name[:])
		result.Rows[i] = models.ReportRow{Name: hex.EncodeToString(name[:]), Incoming: 1}
	}
	return result
}

func BenchmarkReportExportPDF(b *testing.B) {
	result := largeReportFixture()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		out := &reportExportBuffer{limit: maxReportExportBytes}
		require.NoError(b, reportPDF(out, result))
		b.ReportMetric(float64(out.Len()), "bytes/file")
	}
}

func BenchmarkReportExportParallel(b *testing.B) {
	result := largeReportFixture()
	b.ReportAllocs()
	b.ResetTimer()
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

func TestReportPDFRepeatedHeadersAndLongNames(t *testing.T) {
	for _, template := range []string{"organizations", "department_load", "execution_time", "overdue_rate"} {
		t.Run(template, func(t *testing.T) {
			result := &models.ReportResult{Template: template, Rows: make([]models.ReportRow, 60)}
			for i := range result.Rows {
				result.Rows[i] = models.ReportRow{Name: "Начало " + strings.Repeat("Название ", 24) + "Конец", Period: "2026-12", Count: 1, Incoming: 1}
			}
			var out bytes.Buffer
			require.NoError(t, reportPDF(&out, result))
			data := out.Bytes()
			require.True(t, bytes.HasSuffix(bytes.TrimSpace(data), []byte("%%EOF")))
			pages := bytes.Count(data, []byte("/Type /Page\n"))
			require.Greater(t, pages, 1)
			rows := 0
			for range pages {
				page, tail := nextReportPDFPage(t, data)
				data = tail
				require.Contains(t, page, pdfTextLiteral(reportHeaders(template)[0]))
				starts := strings.Count(page, strings.TrimSuffix(pdfTextLiteral("Начало"), ")Tj"))
				ends := strings.Count(page, strings.TrimPrefix(pdfTextLiteral("Конец"), "("))
				require.Positive(t, starts)
				require.Equal(t, starts, ends)
				rows += starts

			}
			require.Equal(t, len(result.Rows), rows)
		})
	}
}
