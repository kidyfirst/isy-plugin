package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
)

// FeishuNotifier delivers job matches to a Feishu custom bot webhook.
type FeishuNotifier struct {
	client *http.Client
}

// NewFeishuNotifier constructs a Feishu webhook notifier.
func NewFeishuNotifier() biz.ChannelNotifier {
	return &FeishuNotifier{
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

// Type returns the canonical channel identifier.
func (n *FeishuNotifier) Type() string { return "feishu" }

// Send posts a text message to msg.Target (Feishu webhook URL) and reports reach status.
func (n *FeishuNotifier) Send(ctx context.Context, msg *biz.NotificationMessage) (*biz.DeliveryResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if msg.Target == "" {
		return &biz.DeliveryResult{
			Status:    biz.DeliveryStatusSkipped,
			IsReached: false,
			LastError: "missing webhook target",
		}, fmt.Errorf("feishu webhook target is empty")
	}

	payload := map[string]any{
		"msg_type": "text",
		"content": map[string]string{
			"text": fmt.Sprintf("[it's you~] %s (%.0f分)\n%s\n%s", msg.Title, msg.Score, msg.Summary, msg.URL),
		},
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return &biz.DeliveryResult{Status: biz.DeliveryStatusFailed, IsReached: false, LastError: err.Error()}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, msg.Target, bytes.NewReader(body))
	if err != nil {
		return &biz.DeliveryResult{Status: biz.DeliveryStatusFailed, IsReached: false, LastError: err.Error()}, err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return &biz.DeliveryResult{Status: biz.DeliveryStatusFailed, IsReached: false, LastError: err.Error()}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("feishu webhook returned status %d", resp.StatusCode)
		return &biz.DeliveryResult{Status: biz.DeliveryStatusFailed, IsReached: false, LastError: err.Error()}, err
	}

	now := time.Now().UTC()
	return &biz.DeliveryResult{
		Status:    biz.DeliveryStatusDelivered,
		IsReached: true,
		ReachedAt: &now,
	}, nil
}
