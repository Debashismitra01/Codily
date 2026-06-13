package tenant

import (
	"context"
	"testing"
)

func TestNormalizeID(t *testing.T) {
	if got := NormalizeID(" acme "); got != "acme" {
		t.Fatalf("expected acme, got %q", got)
	}
	if got := NormalizeID("BAD ID"); got != "" {
		t.Fatalf("expected invalid id to return empty string, got %q", got)
	}
}

func TestContextRoundTrip(t *testing.T) {
	ctx := WithContext(context.Background(), Info{ID: "demo", Role: RoleAdmin})
	info, ok := FromContext(ctx)
	if !ok {
		t.Fatal("expected tenant info in context")
	}
	if info.ID != "demo" || info.Role != RoleAdmin {
		t.Fatalf("unexpected tenant info: %#v", info)
	}
}