package biz

import (
	"context"
	"fmt"
	"sort"
	"sync"
	"time"
)

// Delivery status values stored per notification channel.
const (
	DeliveryStatusPending   = "pending"
	DeliveryStatusDelivered = "delivered"
	DeliveryStatusFailed    = "failed"
	DeliveryStatusSkipped   = "skipped"
)

// NotificationMessage is the channel-agnostic payload dispatched to notifiers.
type NotificationMessage struct {
	NotificationID int64
	UserID         string
	JobID          string
	Target         string
	Title          string
	Summary        string
	URL            string
	Score          float64
	CreatedAt      time.Time
}

// DeliveryResult records whether a channel successfully reached the user.
type DeliveryResult struct {
	Status        string
	IsReached     bool
	ExternalMsgID string
	LastError     string
	ReachedAt     *time.Time
}

// ChannelNotifier is the Strategy interface implemented by every delivery channel
// (in_app, feishu, wecom, dingtalk, email, etc.).
type ChannelNotifier interface {
	Type() string
	Send(ctx context.Context, msg *NotificationMessage) (*DeliveryResult, error)
}

// NotifierRegistry maps channel types to ChannelNotifier implementations so new
// channels can be registered without modifying biz or scheduler logic (OCP).
type NotifierRegistry struct {
	mu        sync.RWMutex
	notifiers map[string]ChannelNotifier
}

// NewNotifierRegistry returns an empty NotifierRegistry.
func NewNotifierRegistry() *NotifierRegistry {
	return &NotifierRegistry{
		notifiers: make(map[string]ChannelNotifier),
	}
}

// Register binds a notifier strategy by its Type().
func (r *NotifierRegistry) Register(n ChannelNotifier) {
	if n == nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.notifiers[n.Type()] = n
}

// Types returns all registered channel types in deterministic sorted order.
func (r *NotifierRegistry) Types() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	types := make([]string, 0, len(r.notifiers))
	for k := range r.notifiers {
		types = append(types, k)
	}
	sort.Strings(types)
	return types
}

// Dispatch delivers msg using the registered notifier for channelType.
func (r *NotifierRegistry) Dispatch(ctx context.Context, channelType string, msg *NotificationMessage) (*DeliveryResult, error) {
	r.mu.RLock()
	notifier, ok := r.notifiers[channelType]
	r.mu.RUnlock()
	if !ok {
		return &DeliveryResult{
			Status:    DeliveryStatusSkipped,
			IsReached: false,
			LastError: "channel not registered",
		}, fmt.Errorf("notifier channel %q not registered", channelType)
	}
	return notifier.Send(ctx, msg)
}
