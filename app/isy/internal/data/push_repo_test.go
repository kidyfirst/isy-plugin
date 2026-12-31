package data_test

import (
	"context"
	"testing"
	"time"

	"github.com/atreus-go/app/isy/internal/biz"
	"github.com/atreus-go/app/isy/internal/data"
)

func TestPushRepoMarksInAppReachedOnAck(t *testing.T) {
	d, cleanup, err := data.OpenSQLite(":memory:", "../../../../deploy/sql/isy_init.sql")
	if err != nil {
		t.Fatalf("NewData: %v", err)
	}
	defer cleanup()

	repo := data.NewPushRepo(d)
	ctx := context.Background()

	notifID, err := repo.CreateNotification(ctx, &biz.NotificationMessage{
		UserID:    "u-1",
		JobID:     "job-1",
		Title:     "Go Engineer",
		Score:     90,
		CreatedAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("CreateNotification: %v", err)
	}

	saved, err := repo.SaveDelivery(ctx, &biz.NotificationDelivery{
		NotificationID: notifID,
		UserID:         "u-1",
		ChannelType:    "in_app",
		Status:         biz.DeliveryStatusPending,
		IsReached:      false,
		UpdatedAt:      time.Now().UTC(),
	})
	if err != nil || saved.IsReached {
		t.Fatalf("expected pending unreached delivery, got %+v err=%v", saved, err)
	}

	acked, err := repo.MarkInAppReached(ctx, "u-1")
	if err != nil || acked != 1 {
		t.Fatalf("expected 1 acked delivery, got %d err=%v", acked, err)
	}

	list, total, err := repo.ListDeliveries(ctx, "u-1", "in_app", biz.ListOption{Offset: 0, Limit: 10})
	if err != nil || total != 1 || !list[0].IsReached || list[0].Status != biz.DeliveryStatusDelivered {
		t.Fatalf("expected delivered reached item, got %+v total=%d err=%v", list, total, err)
	}
}

func TestPushRepoOpenTicketValidationAndStats(t *testing.T) {
	d, cleanup, err := data.OpenSQLite(":memory:", "../../../../deploy/sql/isy_init.sql")
	if err != nil {
		t.Fatalf("OpenSQLite: %v", err)
	}
	defer cleanup()

	repo := data.NewPushRepo(d)
	ctx := context.Background()
	now := time.Now().UTC()

	notifID, err := repo.CreateNotification(ctx, &biz.NotificationMessage{
		UserID:    "u-1",
		JobID:     "job-1",
		Title:     "Frontend TS",
		Score:     100,
		CreatedAt: now,
	})
	if err != nil {
		t.Fatalf("CreateNotification: %v", err)
	}
	if _, err := repo.SaveDelivery(ctx, &biz.NotificationDelivery{
		NotificationID: notifID,
		UserID:         "u-1",
		ChannelType:    "in_app",
		Status:         biz.DeliveryStatusPending,
		IsReached:      false,
		UpdatedAt:      now,
	}); err != nil {
		t.Fatalf("SaveDelivery: %v", err)
	}
	if err := repo.CreateOpenTicket(ctx, notifID, "u-1", "job-1", "tkt_valid_1"); err != nil {
		t.Fatalf("CreateOpenTicket: %v", err)
	}

	// Unreached list returns the pushed notification once.
	unreached, err := repo.ListUnreachedInAppNotifications(ctx, "u-1", 5)
	if err != nil || len(unreached) != 1 || unreached[0].Ticket != "tkt_valid_1" {
		t.Fatalf("expected 1 unreached notification with ticket, got %+v err=%v", unreached, err)
	}

	// Mismatched user/job ticket must not validate.
	notifID2, _ := repo.CreateNotification(ctx, &biz.NotificationMessage{
		UserID:    "u-2",
		JobID:     "job-2",
		Title:     "Other Job",
		Score:     95,
		CreatedAt: now,
	})
	_ = repo.CreateOpenTicket(ctx, notifID2, "u-1", "job-2", "tkt_mismatch")
	if got, err := repo.GetOpenTicket(ctx, "tkt_mismatch"); err != nil || got != nil {
		t.Fatalf("expected mismatched ticket to be rejected, got %+v err=%v", got, err)
	}

	// First open marks opened_at and returns true; second open returns false (idempotent).
	first, err := repo.MarkTicketOpened(ctx, "tkt_valid_1", now)
	if err != nil || !first {
		t.Fatalf("expected first open=true, got %v err=%v", first, err)
	}
	second, err := repo.MarkTicketOpened(ctx, "tkt_valid_1", now.Add(time.Minute))
	if err != nil || second {
		t.Fatalf("expected second open=false, got %v err=%v", second, err)
	}

	stats, err := repo.GetJobPushStats(ctx, []string{"job-1"})
	if err != nil || len(stats) != 1 || stats[0].PushedCount != 1 || stats[0].OpenedCount != 1 || stats[0].OpenRate != 100 {
		t.Fatalf("unexpected stats: %+v err=%v", stats, err)
	}

	// After ACK, unreached list is empty so it is never displayed again in-app.
	if _, err := repo.MarkInAppReached(ctx, "u-1"); err != nil {
		t.Fatalf("MarkInAppReached: %v", err)
	}
	afterAck, err := repo.ListUnreachedInAppNotifications(ctx, "u-1", 5)
	if err != nil || len(afterAck) != 0 {
		t.Fatalf("expected 0 unreached after ack, got %+v err=%v", afterAck, err)
	}
}
