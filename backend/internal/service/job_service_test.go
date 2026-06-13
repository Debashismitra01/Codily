package service

import (
	"context"
	"log/slog"
	"io"
	"testing"

	"codily/internal/tenant"
)

func TestSubmitRejectsViewerRole(t *testing.T) {
	svc := &JobService{log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	ctx := tenant.WithContext(context.Background(), tenant.Info{ID: "acme", Role: tenant.RoleViewer})

	_, err := svc.Submit(ctx, nil)
	if err != ErrForbidden {
		t.Fatalf("expected forbidden error, got %v", err)
	}
}
