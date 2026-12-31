// Package notifier implements extensible ChannelNotifier strategies registered via Wire.
package notifier

import (
	"context"

	"github.com/atreus-go/app/isy/internal/biz"
)

// InAppNotifier leaves notifications pending until pulled by the plugin's `isy digest` call.
type InAppNotifier struct{}

// NewInAppNotifier constructs the default zero-config plugin inbox notifier.
func NewInAppNotifier() biz.ChannelNotifier {
	return &InAppNotifier{}
}

// Type returns the canonical channel identifier.
func (n *InAppNotifier) Type() string { return "in_app" }

// Send queues the message for plugin pull; is_reached becomes true on plugin ACK.
func (n *InAppNotifier) Send(ctx context.Context, _ *biz.NotificationMessage) (*biz.DeliveryResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return &biz.DeliveryResult{
		Status:    biz.DeliveryStatusPending,
		IsReached: false,
	}, nil
}
