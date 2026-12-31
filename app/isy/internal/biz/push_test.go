package biz_test

import (
	"context"
	"errors"
	"testing"

	"github.com/atreus-go/app/isy/internal/biz"
)

type stubNotifier struct {
	channelType string
	fail        bool
	calls       int
}

func (s *stubNotifier) Type() string { return s.channelType }

func (s *stubNotifier) Send(_ context.Context, _ *biz.NotificationMessage) (*biz.DeliveryResult, error) {
	s.calls++
	if s.fail {
		return &biz.DeliveryResult{Status: biz.DeliveryStatusFailed, IsReached: false}, errors.New("network timeout")
	}
	return &biz.DeliveryResult{
		Status:        biz.DeliveryStatusDelivered,
		IsReached:     true,
		ExternalMsgID: "ext-" + s.channelType,
	}, nil
}

func TestNotifierRegistryExtensibleDispatch(t *testing.T) {
	registry := biz.NewNotifierRegistry()
	inApp := &stubNotifier{channelType: "in_app"}
	feishu := &stubNotifier{channelType: "feishu"}
	customSlack := &stubNotifier{channelType: "slack_custom", fail: true}

	registry.Register(inApp)
	registry.Register(feishu)
	registry.Register(customSlack)

	msg := &biz.NotificationMessage{
		NotificationID: 1,
		UserID:         "u-1",
		Title:          "Senior Go Engineer",
	}

	gotInApp, err := registry.Dispatch(context.Background(), "in_app", msg)
	if err != nil || !gotInApp.IsReached {
		t.Fatalf("expected in_app reached, got %+v err=%v", gotInApp, err)
	}

	gotFeishu, err := registry.Dispatch(context.Background(), "feishu", msg)
	if err != nil || !gotFeishu.IsReached || gotFeishu.ExternalMsgID != "ext-feishu" {
		t.Fatalf("expected feishu reached, got %+v err=%v", gotFeishu, err)
	}

	gotSlack, err := registry.Dispatch(context.Background(), "slack_custom", msg)
	if err == nil || gotSlack.IsReached || gotSlack.Status != biz.DeliveryStatusFailed {
		t.Fatalf("expected slack_custom failure recorded, got %+v err=%v", gotSlack, err)
	}

	if _, err := registry.Dispatch(context.Background(), "unknown_channel", msg); err == nil {
		t.Fatalf("expected error for unregistered channel")
	}
}
