package model

import (
	"time"

	"github.com/google/uuid"

	"codily/internal/tenant"
)

type Organization struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Slug      string    `json:"slug"`
	CreatedAt time.Time `json:"created_at"`
}

type Project struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Name           string    `json:"name"`
	Slug           string    `json:"slug"`
	TenantID       string    `json:"tenant_id"`
	CreatedAt      time.Time `json:"created_at"`
}

type ProjectAccess struct {
	OrganizationID uuid.UUID   `json:"organization_id"`
	Organization   string      `json:"organization"`
	ProjectID      uuid.UUID   `json:"project_id"`
	Project        string      `json:"project"`
	TenantID       string      `json:"tenant_id"`
	Role           tenant.Role `json:"role"`
}

type Invite struct {
	ID             uuid.UUID    `json:"id"`
	OrganizationID uuid.UUID    `json:"organization_id"`
	ProjectID      *uuid.UUID   `json:"project_id,omitempty"`
	Email          string       `json:"email"`
	Role           tenant.Role  `json:"role"`
	Status         string       `json:"status"`
	InvitedBy      string       `json:"invited_by"`
	CreatedAt      time.Time    `json:"created_at"`
	AcceptedAt     *time.Time   `json:"accepted_at,omitempty"`
}
