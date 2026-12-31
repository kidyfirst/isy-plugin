// Package client communicates with app/isy over short-timeout HTTP calls.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// Client wraps HTTP API calls to app/isy.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// New creates a Client with a short default timeout so hooks never stall host agents.
func New(baseURL, token string, timeout time.Duration) *Client {
	if timeout <= 0 {
		timeout = 1500 * time.Millisecond
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   token,
		http:    &http.Client{Timeout: timeout},
	}
}

func (c *Client) doJSON(ctx context.Context, method, path string, reqBody, respBody any) error {
	var bodyReader *bytes.Reader
	if reqBody != nil {
		b, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	} else {
		bodyReader = bytes.NewReader(nil)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var env struct {
			Code int32  `json:"code"`
			Msg  string `json:"msg"`
		}
		if json.NewDecoder(resp.Body).Decode(&env) == nil && env.Code != 0 {
			return fmt.Errorf("isy api error %d: %s", env.Code, env.Msg)
		}
		return fmt.Errorf("isy server %s %s returned status %d", method, path, resp.StatusCode)
	}
	if respBody != nil {
		var env struct {
			Code int32           `json:"code"`
			Msg  string          `json:"msg"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&env); err != nil {
			return err
		}
		if env.Code != 0 {
			return fmt.Errorf("isy api error %d: %s", env.Code, env.Msg)
		}
		if len(env.Data) > 0 && string(env.Data) != "null" {
			return json.Unmarshal(env.Data, respBody)
		}
	}
	return nil
}

// RegisterDeviceResponse mirrors auth.v1.RegisterDeviceReply.
type RegisterDeviceResponse struct {
	UserID      string `json:"user_id"`
	DeviceID    string `json:"device_id"`
	AccessToken string `json:"access_token"`
	IsGuest     bool   `json:"is_guest"`
}

// RegisterDevice registers a guest device and receives a bearer token.
func (c *Client) RegisterDevice(ctx context.Context, deviceID, deviceName, osName string) (*RegisterDeviceResponse, error) {
	var out RegisterDeviceResponse
	err := c.doJSON(ctx, http.MethodPost, "/v1/auth/device/register", map[string]string{
		"device_id":   deviceID,
		"device_name": deviceName,
		"os":          osName,
	}, &out)
	if err != nil {
		return nil, err
	}
	return &out, nil
}

// SkillItemPayload mirrors skill.v1.SkillReportItemInput.
type SkillItemPayload struct {
	Keyword     string  `json:"keyword"`
	Category    string  `json:"category"`
	SourceAgent string  `json:"source_agent"`
	Origin      string  `json:"origin"`
	Count       int     `json:"count"`
	Weight      float64 `json:"weight"`
}

// ReportDailySkills uploads one aggregated daily batch.
func (c *Client) ReportDailySkills(ctx context.Context, deviceID, reportDate string, items []SkillItemPayload) error {
	return c.doJSON(ctx, http.MethodPost, "/v1/skills/reports", map[string]any{
		"device_id":   deviceID,
		"report_date": reportDate,
		"items":       items,
	}, nil)
}

// DigestResponse mirrors job.v1.GetDailyDigestReply.
type DigestResponse struct {
	Summary     string `json:"summary"`
	UnreadCount int    `json:"unread_count"`
	Jobs        []struct {
		Score           float64  `json:"score"`
		MatchedKeywords []string `json:"matched_keywords"`
		DetailURL       string   `json:"detail_url"`
		OpenTicket      string   `json:"open_ticket"`
		Job             struct {
			Title   string `json:"title"`
			Company string `json:"company"`
			URL     string `json:"url"`
		} `json:"job"`
	} `json:"jobs"`
}

// GetDigest pulls top matched jobs and ACKs in_app deliveries.
func (c *Client) GetDigest(ctx context.Context, limit int, ack bool) (*DigestResponse, error) {
	path := fmt.Sprintf("/v1/jobs/digest?limit=%d&ack=%t", limit, ack)
	var out DigestResponse
	if err := c.doJSON(ctx, http.MethodGet, path, nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
