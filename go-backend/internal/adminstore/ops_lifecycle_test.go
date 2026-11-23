package adminstore

import (
	"context"
	"errors"
	"testing"
)

func TestCheckOpsWriteAllowedFailClosedUnit(t *testing.T) {
	var nilClient *Client
	if err := nilClient.CheckOpsWriteAllowed(context.Background()); !errors.Is(err, ErrOpsWriteFreezeUnavailable) {
		t.Fatalf("expected ErrOpsWriteFreezeUnavailable for nil client, got %v", err)
	}

	disabledClient := &Client{opsWriteFreezeCheckEnabled: false}
	if err := disabledClient.CheckOpsWriteAllowed(context.Background()); err != nil {
		t.Fatalf("expected nil when check disabled, got %v", err)
	}

	enabledNoDB := &Client{opsWriteFreezeCheckEnabled: true}
	if err := enabledNoDB.CheckOpsWriteAllowed(context.Background()); !errors.Is(err, ErrOpsWriteFreezeUnavailable) {
		t.Fatalf("expected ErrOpsWriteFreezeUnavailable when db=nil, got %v", err)
	}

	rep, err := enabledNoDB.InvalidateActiveLeasesOnDrain(context.Background(), "")
	if err != nil || rep.TerminatedRunningGenerations != 0 || rep.ResetAcceptedGenerations != 0 {
		t.Fatalf("expected safe empty drain report for empty nodeID, got rep=%+v err=%v", rep, err)
	}
}
