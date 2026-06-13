package tenant

import (
	stdctx "context"
	"regexp"
	"strings"
)

type Role string

const (
	RoleOwner    Role = "owner"
	RoleAdmin    Role = "admin"
	RoleOperator Role = "operator"
	RoleViewer   Role = "viewer"

	DefaultTenantID = "demo"
)

var tenantIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type contextKey struct{}

type Info struct {
	ID   string
	Role Role
}

func ValidateID(id string) bool {
	return tenantIDPattern.MatchString(strings.TrimSpace(id))
}

func NormalizeID(id string) string {
	id = strings.TrimSpace(strings.ToLower(id))
	if id == "" {
		return DefaultTenantID
	}
	if !ValidateID(id) {
		return ""
	}
	return id
}

func NormalizeRole(role string) Role {
	switch Role(strings.ToLower(strings.TrimSpace(role))) {
	case RoleOwner:
		return RoleOwner
	case RoleAdmin:
		return RoleAdmin
	case RoleOperator:
		return RoleOperator
	case RoleViewer:
		return RoleViewer
	default:
		return RoleOwner
	}
}

func ValidateRole(role string) bool {
	switch NormalizeRole(role) {
	case RoleOwner, RoleAdmin, RoleOperator, RoleViewer:
		return true
	default:
		return false
	}
}

func CanWrite(role Role) bool {
	return role == RoleOwner || role == RoleAdmin || role == RoleOperator
}

func WithContext(ctx stdctx.Context, info Info) stdctx.Context {
	return stdctx.WithValue(ctx, contextKey{}, info)
}

func FromContext(ctx stdctx.Context) (Info, bool) {
	v := ctx.Value(contextKey{})
	if v == nil {
		return Info{}, false
	}
	info, ok := v.(Info)
	return info, ok && info.ID != ""
}

func IDFromContext(ctx stdctx.Context) (string, bool) {
	info, ok := FromContext(ctx)
	if !ok {
		return "", false
	}
	return info.ID, true
}

func RoleFromContext(ctx stdctx.Context) (Role, bool) {
	info, ok := FromContext(ctx)
	if !ok {
		return RoleOwner, false
	}
	return info.Role, true
}