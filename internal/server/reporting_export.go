package server

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"

	"github.com/phpdave11/gofpdf"
	"github.com/xuri/excelize/v2"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/reportassets"
)

const maxReportExportBytes = 50 << 20

type reportExportBuffer struct {
	bytes.Buffer
	limit int
}

func (b *reportExportBuffer) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.Len() {
		return 0, models.NewBadRequest("отчёт превышает 50 МБ")
	}
	return b.Buffer.Write(p)
}

func (api *managementAPI) exportReport(w http.ResponseWriter, r *http.Request) {
	var contentType string
	var render func(io.Writer, *models.ReportResult) error
	format := r.PathValue("format")
	switch format {
	case "xlsx":
		contentType, render = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", reportXLSX
	case "pdf":
		contentType, render = "application/pdf", reportPDF
	default:
		writeUserError(w, models.NewBadRequest("неизвестный формат отчёта"))
		return
	}
	var req models.ReportRequest
	if err := decodeJSON(r, &req); err != nil {
		writeAPIError(w, http.StatusBadRequest, "invalid_request", err)
		return
	}
	service := api.reportService(w, r)
	if service == nil {
		return
	}
	if api.reportExports.Add(1) > 2 {
		api.reportExports.Add(-1)
		writeAPIError(w, http.StatusServiceUnavailable, "report_export_busy", fmt.Errorf("достигнут предел одновременных выгрузок"))
		return
	}
	defer api.reportExports.Add(-1)
	result, err := service.Run(r.Context(), req)
	if err != nil {
		writeUserError(w, err)
		return
	}
	body := &reportExportBuffer{limit: maxReportExportBytes}
	if err := render(body, result); err != nil {
		writeUserError(w, err)
		return
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fmt.Sprintf("report-%s-%s.%s", result.Template, result.EndDate, format)}))
	w.Header().Set("Content-Length", fmt.Sprint(body.Len()))
	w.WriteHeader(http.StatusOK)
	_, _ = body.WriteTo(w)
}

func reportTitle(template string) string {
	switch template {
	case "organizations":
		return "Письма по организациям"
	case "department_load":
		return "Нагрузка подразделений"
	case "execution_time":
		return "Среднее время исполнения"
	case "overdue_rate":
		return "Доля просрочки"
	default:
		return "Отчёт"
	}
}

func reportHeaders(template string) []string {
	switch template {
	case "organizations":
		return []string{"Организация", "Входящих", "Исходящих"}
	case "department_load":
		return []string{"Период", "Подразделение", "Контролей"}
	case "execution_time":
		return []string{"Подразделение", "Контролей", "Среднее, суток"}
	default:
		return []string{"Подразделение", "Контролей со сроком", "С просрочкой", "Доля, %"}
	}
}

func reportValues(template string, row models.ReportRow) []any {
	switch template {
	case "organizations":
		return []any{row.Name, row.Incoming, row.Outgoing}
	case "department_load":
		return []any{row.Period, row.Name, row.Count}
	case "execution_time":
		return []any{row.Name, row.Count, row.Metric}
	default:
		return []any{row.Name, row.Count, row.Overdue, row.Metric}
	}
}

func safeSpreadsheetText(value string) string {
	if value != "" && strings.ContainsRune("=+-@\t\r", rune(value[0])) {
		return "'" + value
	}
	return value
}

func reportXLSX(out io.Writer, result *models.ReportResult) error {
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "Отчёт"
	f.SetSheetName("Sheet1", sheet)
	metadata := []string{reportTitle(result.Template), "Период: " + result.StartDate + " — " + result.EndDate,
		"Сформировано: " + result.GeneratedAt + "; часовой пояс: " + result.Timezone, result.Definition + " (версия " + fmt.Sprint(result.Version) + ")", result.Filters}
	for i, value := range metadata {
		_ = f.SetCellStr(sheet, fmt.Sprintf("A%d", i+1), value)
	}
	_ = f.SetCellStr(sheet, "A6", reportSummaryText(result))
	for col, label := range reportHeaders(result.Template) {
		cell, _ := excelize.CoordinatesToCellName(col+1, 7)
		_ = f.SetCellStr(sheet, cell, label)
	}
	for i, row := range result.Rows {
		for col, value := range reportValues(result.Template, row) {
			cell, _ := excelize.CoordinatesToCellName(col+1, i+8)
			if label, ok := value.(string); ok {
				value = safeSpreadsheetText(label)
			}
			if err := f.SetCellValue(sheet, cell, value); err != nil {
				return err
			}
		}
	}
	_ = f.SetColWidth(sheet, "A", "A", 34)
	_ = f.SetColWidth(sheet, "B", "D", 20)
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 7, TopLeftCell: "A8", ActivePane: "bottomLeft"})
	_, err := f.WriteTo(out)
	return err
}

func reportPDF(out io.Writer, result *models.ReportResult) error {
	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(12, 12, 12)
	pdf.SetAutoPageBreak(true, 16)
	pdf.AddUTF8FontFromBytes("DejaVu", "", reportassets.DejaVuSans)
	pdf.AddPage()
	pdf.SetFont("DejaVu", "", 15)
	pdf.MultiCell(186, 9, reportTitle(result.Template), "", "L", false)
	pdf.SetFont("DejaVu", "", 9)
	pdf.MultiCell(186, 6, "Период: "+result.StartDate+" — "+result.EndDate+"  •  Сформировано: "+result.GeneratedAt+"; часовой пояс: "+result.Timezone, "", "L", false)
	pdf.MultiCell(186, 6, result.Definition+" (версия "+fmt.Sprint(result.Version)+")", "", "L", false)
	pdf.MultiCell(186, 6, result.Filters, "", "L", false)
	pdf.MultiCell(186, 6, reportSummaryText(result), "", "L", false)
	pdf.Ln(3)
	headers := reportHeaders(result.Template)
	widths := reportPDFWidths(result.Template)
	const lineHeight = 4.5
	rowHeight := func(values []string) float64 {
		height := 8.0
		for i, value := range values {
			lines := pdf.SplitText(value, widths[i]-4)
			if h := float64(len(lines))*lineHeight + 2; h > height {
				height = h
			}
		}
		return height
	}
	writeRow := func(values []string, height float64) {
		x, y := pdf.GetX(), pdf.GetY()
		for i, value := range values {
			pdf.Rect(x, y, widths[i], height, "D")
			pdf.SetXY(x+2, y+1)
			pdf.MultiCell(widths[i]-4, lineHeight, value, "", "L", false)
			x += widths[i]
		}
		pdf.SetXY(12, y+height)
	}
	headerHeight := rowHeight(headers)
	writeRow(headers, headerHeight)
	for _, row := range result.Rows {
		values := make([]string, 0, len(headers))
		for _, value := range reportValues(result.Template, row) {
			values = append(values, fmt.Sprint(value))
		}
		height := rowHeight(values)
		if pdf.GetY()+height > 278 {
			pdf.AddPage()
			writeRow(headers, headerHeight)
		}
		writeRow(values, height)
	}
	if len(result.Rows) == 0 {
		pdf.CellFormat(186, 8, "Нет данных за выбранный период", "", 0, "L", false, 0, "")
	}
	return pdf.Output(out)
}

func reportPDFWidths(template string) []float64 {
	switch template {
	case "organizations":
		return []float64{124, 30, 32}
	case "department_load":
		return []float64{32, 122, 32}
	case "execution_time":
		return []float64{114, 32, 40}
	default:
		return []float64{80, 46, 35, 25}
	}
}

func reportSummaryText(result *models.ReportResult) string {
	return fmt.Sprintf("%s; уникальных документов %d", reportTotals(result), result.Summary.UniqueDocuments)
}

func reportTotals(result *models.ReportResult) string {
	s := result.Summary
	switch result.Template {
	case "organizations":
		return fmt.Sprintf("Итого по организациям: входящих %d, исходящих %d", s.Incoming, s.Outgoing)
	case "department_load":
		return fmt.Sprintf("Всего контролей: %d", s.Count)
	case "execution_time":
		if s.Count == 0 {
			return "Контролей нет; среднее время: нет данных"
		}
		return fmt.Sprintf("Всего контролей: %d; среднее время: %.1f суток", s.Count, s.Metric)
	default:
		if s.Count == 0 {
			return fmt.Sprintf("Контролей со сроком нет; доля: нет данных; открытая просрочка: %d", s.OpenOverdue)
		}
		return fmt.Sprintf("Контролей со сроком: %d; просрочено: %d; доля: %.1f %%; открытая просрочка: %d", s.Count, s.Overdue, s.Metric, s.OpenOverdue)
	}
}
