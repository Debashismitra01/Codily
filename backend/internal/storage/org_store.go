package storage

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"codily/internal/model"
	"codily/internal/tenant"
)

type OrgStore struct {
	pool *pgxpool.Pool
}

func NewOrgStore(pool *pgxpool.Pool) *OrgStore {
	return &OrgStore{pool: pool}
}

var slugCleanup = regexp.MustCompile(`[^a-z0-9_-]+`)

func Slug(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = slugCleanup.ReplaceAllString(value, "-")
	value = strings.Trim(value, "-_")
	if value == "" {
		return "default"
	}
	if len(value) > 48 {
		value = value[:48]
	}
	return value
}

func IdentityKeys(provider, subject, email string) []string {
	keys := []string{}
	if provider != "" && subject != "" {
		keys = append(keys, strings.ToLower(provider+":"+subject))
	}
	if email != "" {
		keys = append(keys, strings.ToLower(strings.TrimSpace(email)))
	}
	return keys
}

func PrimaryIdentity(provider, subject, email string) string {
	keys := IdentityKeys(provider, subject, email)
	if len(keys) == 0 {
		return ""
	}
	return keys[0]
}

func (s *OrgStore) CreateOrganization(ctx context.Context, name, ownerIdentity, ownerEmail string) (*model.Organization, *model.Project, error) {
	now := time.Now().UTC()
	org := &model.Organization{ID: uuid.New(), Name: strings.TrimSpace(name), Slug: Slug(name), CreatedAt: now}
	project := &model.Project{
		ID:             uuid.New(),
		OrganizationID: org.ID,
		Name:           "Default",
		Slug:           "default",
		TenantID:       org.Slug + "-default",
		CreatedAt:      now,
	}
	if ownerIdentity == "" {
		return nil, nil, fmt.Errorf("owner identity is required")
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)

	if _, err := tx.Exec(ctx, `INSERT INTO organizations (id, name, slug, created_at) VALUES ($1, $2, $3, $4)`, org.ID, org.Name, org.Slug, org.CreatedAt); err != nil {
		return nil, nil, err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO projects (id, organization_id, name, slug, tenant_id, created_at) VALUES ($1, $2, $3, $4, $5, $6)`, project.ID, project.OrganizationID, project.Name, project.Slug, project.TenantID, project.CreatedAt); err != nil {
		return nil, nil, err
	}
	if err := upsertOrgMember(ctx, tx, org.ID, ownerIdentity, ownerEmail, tenant.RoleOwner, now); err != nil {
		return nil, nil, err
	}
	if err := upsertProjectMember(ctx, tx, project.ID, ownerIdentity, ownerEmail, tenant.RoleOwner, now); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}
	return org, project, nil
}

func (s *OrgStore) CreateProject(ctx context.Context, orgID uuid.UUID, name, creatorIdentity, creatorEmail string) (*model.Project, error) {
	role, ok, err := s.OrgRole(ctx, orgID, creatorIdentity)
	if err != nil {
		return nil, err
	}
	if !ok || (role != tenant.RoleOwner && role != tenant.RoleAdmin) {
		return nil, ErrForbidden
	}
	now := time.Now().UTC()
	slug := Slug(name)
	var orgSlug string
	if err := s.pool.QueryRow(ctx, `SELECT slug FROM organizations WHERE id = $1`, orgID).Scan(&orgSlug); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	project := &model.Project{
		ID:             uuid.New(),
		OrganizationID: orgID,
		Name:           strings.TrimSpace(name),
		Slug:           slug,
		TenantID:       orgSlug + "-" + slug,
		CreatedAt:      now,
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `INSERT INTO projects (id, organization_id, name, slug, tenant_id, created_at) VALUES ($1, $2, $3, $4, $5, $6)`, project.ID, project.OrganizationID, project.Name, project.Slug, project.TenantID, project.CreatedAt); err != nil {
		return nil, err
	}
	if err := upsertProjectMember(ctx, tx, project.ID, creatorIdentity, creatorEmail, tenant.RoleOwner, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return project, nil
}

func (s *OrgStore) Invite(ctx context.Context, orgID uuid.UUID, projectID *uuid.UUID, email string, role tenant.Role, invitedBy string) (*model.Invite, error) {
	if role == tenant.RoleOwner {
		return nil, fmt.Errorf("owner role cannot be assigned by invite")
	}
	inviterRole, ok, err := s.OrgRole(ctx, orgID, invitedBy)
	if err != nil {
		return nil, err
	}
	if !ok || (inviterRole != tenant.RoleOwner && inviterRole != tenant.RoleAdmin) {
		return nil, ErrForbidden
	}
	now := time.Now().UTC()
	invite := &model.Invite{
		ID:             uuid.New(),
		OrganizationID: orgID,
		ProjectID:      projectID,
		Email:          strings.ToLower(strings.TrimSpace(email)),
		Role:           role,
		Status:         "pending",
		InvitedBy:      invitedBy,
		CreatedAt:      now,
	}
	_, err = s.pool.Exec(ctx, `INSERT INTO org_invites (id, organization_id, project_id, email, role, status, invited_by, created_at) VALUES ($1, $2, $3, $4, $5, 'pending', $6, $7)`,
		invite.ID, invite.OrganizationID, invite.ProjectID, invite.Email, string(invite.Role), invite.InvitedBy, invite.CreatedAt)
	if err != nil {
		return nil, err
	}
	return invite, nil
}

func (s *OrgStore) OrgRole(ctx context.Context, orgID uuid.UUID, identity string) (tenant.Role, bool, error) {
	var role string
	err := s.pool.QueryRow(ctx, `SELECT role FROM org_members WHERE organization_id = $1 AND identity_key = $2`, orgID, identity).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return tenant.NormalizeRole(role), true, nil
}

func (s *OrgStore) ResolveAccess(ctx context.Context, provider, subject, email string) ([]model.ProjectAccess, error) {
	keys := IdentityKeys(provider, subject, email)
	if len(keys) == 0 {
		return nil, nil
	}
	if email != "" {
		if err := s.acceptPendingInvites(ctx, keys[0], strings.ToLower(email)); err != nil {
			return nil, err
		}
	}
	rows, err := s.pool.Query(ctx, `
SELECT o.id, o.name, p.id, p.name, p.tenant_id,
       COALESCE(pm.role, om.role) AS role
FROM organizations o
JOIN projects p ON p.organization_id = o.id
LEFT JOIN org_members om ON om.organization_id = o.id AND om.identity_key = ANY($1)
LEFT JOIN project_members pm ON pm.project_id = p.id AND pm.identity_key = ANY($1)
WHERE om.identity_key IS NOT NULL OR pm.identity_key IS NOT NULL
ORDER BY o.created_at, p.created_at`, keys)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	access := []model.ProjectAccess{}
	for rows.Next() {
		var item model.ProjectAccess
		var role string
		if err := rows.Scan(&item.OrganizationID, &item.Organization, &item.ProjectID, &item.Project, &item.TenantID, &role); err != nil {
			return nil, err
		}
		item.Role = tenant.NormalizeRole(role)
		access = append(access, item)
	}
	return access, rows.Err()
}

func (s *OrgStore) acceptPendingInvites(ctx context.Context, identity, email string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT id, organization_id, project_id, role FROM org_invites WHERE lower(email) = lower($1) AND status = 'pending'`, email)
	if err != nil {
		return err
	}
	defer rows.Close()
	now := time.Now().UTC()
	for rows.Next() {
		var id, orgID uuid.UUID
		var projectID *uuid.UUID
		var roleText string
		if err := rows.Scan(&id, &orgID, &projectID, &roleText); err != nil {
			return err
		}
		role := tenant.NormalizeRole(roleText)
		if projectID == nil {
			if err := upsertOrgMember(ctx, tx, orgID, identity, email, role, now); err != nil {
				return err
			}
		} else if err := upsertProjectMember(ctx, tx, *projectID, identity, email, role, now); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE org_invites SET status = 'accepted', accepted_at = $2 WHERE id = $1`, id, now); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type memberTx interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func upsertOrgMember(ctx context.Context, tx memberTx, orgID uuid.UUID, identity, email string, role tenant.Role, now time.Time) error {
	_, err := tx.Exec(ctx, `
INSERT INTO org_members (organization_id, identity_key, email, role, created_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (organization_id, identity_key) DO UPDATE SET role = EXCLUDED.role, email = EXCLUDED.email`,
		orgID, identity, email, string(role), now)
	return err
}

func upsertProjectMember(ctx context.Context, tx memberTx, projectID uuid.UUID, identity, email string, role tenant.Role, now time.Time) error {
	_, err := tx.Exec(ctx, `
INSERT INTO project_members (project_id, identity_key, email, role, created_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (project_id, identity_key) DO UPDATE SET role = EXCLUDED.role, email = EXCLUDED.email`,
		projectID, identity, email, string(role), now)
	return err
}
