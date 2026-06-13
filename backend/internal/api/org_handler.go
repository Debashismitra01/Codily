package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"codily/internal/auth"
	"codily/internal/model"
	"codily/internal/storage"
	"codily/internal/tenant"
)

type OrgHandler struct {
	orgs *storage.OrgStore
	auth *auth.Manager
}

func NewOrgHandler(orgs *storage.OrgStore, authn *auth.Manager) *OrgHandler {
	return &OrgHandler{orgs: orgs, auth: authn}
}

func (h *OrgHandler) ListProjects(c *gin.Context) {
	session, ok := sessionFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	projects, err := h.auth.ResolveProjects(c.Request.Context(), session)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to load projects"})
		return
	}
	if projects == nil {
		projects = []model.ProjectAccess{}
	}
	c.JSON(http.StatusOK, gin.H{"projects": projects, "count": len(projects)})
}

func (h *OrgHandler) CreateOrganization(c *gin.Context) {
	session, ok := sessionFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	identity := storage.PrimaryIdentity(session.Provider, session.Subject, session.Email)
	org, project, err := h.orgs.CreateOrganization(c.Request.Context(), name, identity, session.Email)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	updated := h.auth.WithTenant(session, project.TenantID, tenant.RoleOwner)
	if err := h.writeSession(c, updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to update session"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"organization": org,
		"project":      project,
		"tenant_id":    project.TenantID,
		"role":         tenant.RoleOwner,
	})
}

func (h *OrgHandler) CreateProject(c *gin.Context) {
	session, ok := sessionFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	orgID, err := uuid.Parse(c.Param("orgId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid organization id"})
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "name is required"})
		return
	}
	identity := storage.PrimaryIdentity(session.Provider, session.Subject, session.Email)
	project, err := h.orgs.CreateProject(c.Request.Context(), orgID, name, identity, session.Email)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		case errors.Is(err, storage.ErrNotFound):
			c.JSON(http.StatusNotFound, gin.H{"error": "organization not found"})
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		}
		return
	}
	updated := h.auth.WithTenant(session, project.TenantID, tenant.RoleOwner)
	if err := h.writeSession(c, updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to update session"})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"project":   project,
		"tenant_id": project.TenantID,
		"role":      tenant.RoleOwner,
	})
}

func (h *OrgHandler) Invite(c *gin.Context) {
	session, ok := sessionFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	orgID, err := uuid.Parse(c.Param("orgId"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid organization id"})
		return
	}
	var req struct {
		Email     string     `json:"email"`
		Role      string     `json:"role"`
		ProjectID *uuid.UUID `json:"project_id"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if email == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "email is required"})
		return
	}
	role := tenant.NormalizeRole(req.Role)
	if !tenant.ValidateRole(string(role)) || role == tenant.RoleOwner {
		c.JSON(http.StatusBadRequest, gin.H{"error": "role must be admin, operator, or viewer"})
		return
	}
	identity := storage.PrimaryIdentity(session.Provider, session.Subject, session.Email)
	invite, err := h.orgs.Invite(c.Request.Context(), orgID, req.ProjectID, email, role, identity)
	if err != nil {
		switch {
		case errors.Is(err, storage.ErrForbidden):
			c.JSON(http.StatusForbidden, gin.H{"error": "insufficient permissions"})
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		}
		return
	}
	c.JSON(http.StatusCreated, invite)
}

func (h *OrgHandler) SwitchSession(c *gin.Context) {
	session, ok := sessionFromContext(c)
	if !ok {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
		return
	}
	var req struct {
		TenantID string `json:"tenant_id"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid JSON body"})
		return
	}
	updated, err := h.auth.SelectTenant(c.Request.Context(), session, req.TenantID)
	if err != nil {
		if errors.Is(err, auth.ErrForbidden) {
			c.JSON(http.StatusForbidden, gin.H{"error": "project access denied"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.writeSession(c, updated); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to update session"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"tenant_id": updated.TenantID,
		"role":      updated.Role,
	})
}

func (h *OrgHandler) writeSession(c *gin.Context, session *auth.Session) error {
	token, err := h.auth.Sign(session)
	if err != nil {
		return err
	}
	h.auth.SetSessionCookie(c.Writer, token)
	return nil
}

const ctxSessionKey = "auth_session"

func sessionFromContext(c *gin.Context) (*auth.Session, bool) {
	value, ok := c.Get(ctxSessionKey)
	if !ok {
		return nil, false
	}
	session, ok := value.(*auth.Session)
	return session, ok && session != nil
}
