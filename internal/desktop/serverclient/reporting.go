package serverclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

type ReportingClient interface {
	RunReport(context.Context, models.ReportRequest, string) (*models.ReportResult, error)
	GetReportFilters(context.Context, string) (*models.ReportFilters, error)
	ExportReport(context.Context, models.ReportRequest, string, string) (string, io.ReadCloser, error)
}

func (c *Client) RunReport(ctx context.Context, req models.ReportRequest, scope string) (*models.ReportResult, error) {
	var result models.ReportResult
	if err := c.doUserRequest(ctx, http.MethodPost, "/api/v1/reports/run?scope="+url.QueryEscape(scope), req, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) GetReportFilters(ctx context.Context, scope string) (*models.ReportFilters, error) {
	var result models.ReportFilters
	if err := c.doUserRequest(ctx, http.MethodGet, "/api/v1/reports/filters?scope="+url.QueryEscape(scope), nil, http.StatusOK, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) ExportReport(ctx context.Context, req models.ReportRequest, format, scope string) (string, io.ReadCloser, error) {
	if format != "xlsx" && format != "pdf" {
		return "", nil, models.NewBadRequest("неизвестный формат отчёта")
	}
	body, err := json.Marshal(req)
	if err != nil {
		return "", nil, err
	}
	httpReq, err := c.authenticatedRequestWithBody(ctx, http.MethodPost, "/api/v1/reports/export/"+format+"?scope="+url.QueryEscape(scope), bytes.NewReader(body))
	if err != nil {
		return "", nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.doAuthenticated(httpReq)
	if err != nil {
		return "", nil, fmt.Errorf("docflow-server is unavailable: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		defer resp.Body.Close()
		return "", nil, decodeAuthError(resp)
	}
	const maxReportBytes = 50 << 20
	if resp.ContentLength < 0 || resp.ContentLength > maxReportBytes {
		resp.Body.Close()
		return "", nil, fmt.Errorf("invalid report size")
	}
	_, params, err := mime.ParseMediaType(resp.Header.Get("Content-Disposition"))
	if err != nil || params["filename"] == "" {
		resp.Body.Close()
		return "", nil, fmt.Errorf("missing report filename")
	}
	return params["filename"], resp.Body, nil
}
