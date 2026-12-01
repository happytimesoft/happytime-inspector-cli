package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	DefaultPort = 8787
	APIVersion  = 1
)

type Client struct {
	BaseURL string
	HTTP    *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTP: &http.Client{
			Timeout: 15 * time.Minute,
		},
	}
}

func NewForPort(port int) *Client {
	return New(fmt.Sprintf("http://127.0.0.1:%d", port))
}

type Status struct {
	Version    string            `json:"version"`
	Edition    string            `json:"edition"`
	APIVersion int               `json:"apiVersion"`
	SDK        bool              `json:"sdk"`
	Links      map[string]string `json:"links"`
}

type ScanRequest struct {
	Host        string `json:"host,omitempty"`
	Port        int    `json:"port,omitempty"`
	HTTPS       bool   `json:"https,omitempty"`
	Interface   string `json:"interface,omitempty"`
	User        string `json:"user,omitempty"`
	Pass        string `json:"pass,omitempty"`
	RTSPUser    string `json:"rtspUser,omitempty"`
	RTSPPass    string `json:"rtspPass,omitempty"`
	Profile     string `json:"profile,omitempty"`
	Lang        string `json:"lang,omitempty"`
	Timeout     int    `json:"timeout,omitempty"`
	Duration    int    `json:"duration,omitempty"`
	Jobs        int    `json:"jobs,omitempty"`
	UDP         bool   `json:"udp,omitempty"`
	StreamProbe *bool  `json:"streamProbe,omitempty"`
	Probe       *bool  `json:"probe,omitempty"`
}

type ReportResponse struct {
	HTML    string `json:"html"`
	PDF     string `json:"pdf"`
	Warning string `json:"warning"`
}

func (c *Client) Status(ctx context.Context) (Status, error) {
	var status Status
	err := c.getJSON(ctx, "/api/status", &status, 5*time.Second)
	return status, err
}

func (c *Client) Scan(ctx context.Context, req ScanRequest) (json.RawMessage, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	return c.post(ctx, "/api/scan", body)
}

func (c *Client) Report(ctx context.Context, payload map[string]any) (ReportResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return ReportResponse{}, err
	}
	raw, err := c.post(ctx, "/api/report", body)
	if err != nil {
		return ReportResponse{}, err
	}
	var res ReportResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return ReportResponse{}, err
	}
	return res, nil
}

func (c *Client) Get(ctx context.Context, path string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return io.ReadAll(resp.Body)
}

func (c *Client) getJSON(ctx context.Context, path string, out any, timeout time.Duration) error {
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, c.BaseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		data, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func (c *Client) post(ctx context.Context, path string, body []byte) (json.RawMessage, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(data, &apiErr) == nil && apiErr.Error != "" {
			return nil, fmt.Errorf("%s", apiErr.Error)
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	if !json.Valid(data) {
		return nil, fmt.Errorf("engine returned invalid JSON")
	}
	return data, nil
}
