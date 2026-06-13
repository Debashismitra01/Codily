package api

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"codily/internal/auth"
	"codily/internal/model"
	"codily/internal/tenant"
)

// context key names
const (
	ctxReqIDKey = "req_id"
	ctxJobIDKey = "job_id"
)

func NewRouter(h *Handler, org *OrgHandler, log *slog.Logger, authn *auth.Manager) http.Handler {
	r := gin.New()

	r.Use(gin.Recovery())
	r.Use(requestIDMiddleware())
	r.Use(corsMiddleware(authn))
	r.Use(structuredLogger(log))
	r.Use(timeoutMiddleware(30 * time.Second))

	r.GET("/health", func(c *gin.Context) { h.Health(c.Writer, c.Request) })
	r.GET("/ready", func(c *gin.Context) { h.Ready(c.Writer, c.Request) })

	authRoutes := r.Group("/auth")
	authRoutes.GET("/:provider/login", oauthLoginHandler(authn))
	authRoutes.GET("/:provider/callback", oauthCallbackHandler(authn))
	authRoutes.POST("/logout", logoutHandler(authn))
	authRoutes.GET("/me", authMiddleware(authn), meHandler(authn))
	authRoutes.POST("/session", authMiddleware(authn), orgSwitchHandler(org))

	protected := r.Group("")
	protected.Use(authMiddleware(authn))

	if org != nil {
		protected.GET("/projects", org.ListProjects)
		protected.POST("/organizations", org.CreateOrganization)
		protected.POST("/organizations/:orgId/projects", org.CreateProject)
		protected.POST("/organizations/:orgId/invites", org.Invite)
	}

	jobs := protected.Group("/jobs")
	jobs.Use(requireTenantMiddleware(authn))
	jobs.POST("/", func(c *gin.Context) { h.SubmitJob(c.Writer, c.Request) })
	jobs.GET("/", func(c *gin.Context) { h.ListJobs(c.Writer, c.Request) })
	jobs.POST("/:id/cancel", func(c *gin.Context) {
		req := c.Request.WithContext(context.WithValue(c.Request.Context(), ctxJobIDKey, c.Param("id")))
		h.CancelJob(c.Writer, req)
	})
	// /dead must come before /:id
	jobs.GET("/dead", func(c *gin.Context) { h.ListDeadLettered(c.Writer, c.Request) })
	jobs.GET("/:id", func(c *gin.Context) {
		req := c.Request.WithContext(context.WithValue(c.Request.Context(), ctxJobIDKey, c.Param("id")))
		h.GetJob(c.Writer, req)
	})
	jobs.POST("/:id/requeue", func(c *gin.Context) {
		req := c.Request.WithContext(context.WithValue(c.Request.Context(), ctxJobIDKey, c.Param("id")))
		h.RequeueJob(c.Writer, req)
	})

	protected.GET("/metrics", requireTenantMiddleware(authn), func(c *gin.Context) { h.Metrics(c.Writer, c.Request) })

	return r
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// generate or propagate request id
		id := c.GetHeader("X-Request-ID")
		if id == "" {
			id = uuid.NewString()
			c.Header("X-Request-ID", id)
		}
		// set in context for handlers
		c.Request = c.Request.WithContext(context.WithValue(c.Request.Context(), ctxReqIDKey, id))
		c.Next()
	}
}

func structuredLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		tenantID, _ := tenant.IDFromContext(c.Request.Context())
		role, _ := tenant.RoleFromContext(c.Request.Context())
		log.Info("request",
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", c.Request.Context().Value(ctxReqIDKey),
			"tenant_id", tenantID,
			"tenant_role", role,
		)
	}
}

func authMiddleware(authn *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authn == nil || !authn.Enabled() {
			tenantID := tenant.NormalizeID(c.GetHeader("X-Tenant-ID"))
			if tenantID == "" {
				c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid tenant id"})
				return
			}
			role := tenant.NormalizeRole(c.GetHeader("X-Tenant-Role"))
			ctx := tenant.WithContext(c.Request.Context(), tenant.Info{ID: tenantID, Role: role})
			c.Request = c.Request.WithContext(ctx)
			c.Header("X-Tenant-ID", tenantID)
			c.Header("X-Tenant-Role", string(role))
			c.Next()
			return
		}

		session, err := authn.ReadSession(c.Request)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		c.Set(ctxSessionKey, session)
		if session.TenantID != "" {
			ctx := tenant.WithContext(c.Request.Context(), tenant.Info{ID: session.TenantID, Role: session.Role})
			c.Request = c.Request.WithContext(ctx)
			c.Header("X-Tenant-ID", session.TenantID)
			c.Header("X-Tenant-Role", string(session.Role))
		}
		c.Next()
		return
	}
}

func requireTenantMiddleware(authn *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authn == nil || !authn.Enabled() {
			c.Next()
			return
		}
		session, ok := sessionFromContext(c)
		if !ok || session.TenantID == "" {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "select or create a project first", "code": "no_project"})
			return
		}
		c.Next()
	}
}

func orgSwitchHandler(org *OrgHandler) gin.HandlerFunc {
	if org == nil {
		return func(c *gin.Context) {
			c.JSON(http.StatusNotFound, gin.H{"error": "project switching is unavailable"})
		}
	}
	return org.SwitchSession
}

func timeoutMiddleware(d time.Duration) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), d)
		defer cancel()
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}

func oauthLoginHandler(authn *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authn == nil || !authn.Enabled() {
			c.JSON(http.StatusNotFound, gin.H{"error": "authentication is disabled"})
			return
		}
		state, err := auth.NewState()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to start oauth flow"})
			return
		}
		redirectURL, err := authn.LoginURL(c.Param("provider"), state)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		auth.SetStateCookie(c.Writer, authn.PublicURL(), state)
		c.Redirect(http.StatusFound, redirectURL)
	}
}

func oauthCallbackHandler(authn *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authn == nil || !authn.Enabled() {
			c.JSON(http.StatusNotFound, gin.H{"error": "authentication is disabled"})
			return
		}
		if !auth.ValidateStateCookie(c.Writer, c.Request, authn.PublicURL(), c.Query("state")) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "invalid oauth state"})
			return
		}
		session, err := authn.Exchange(c.Request.Context(), c.Param("provider"), c.Query("code"))
		if err != nil {
			status := http.StatusBadGateway
			if err == auth.ErrForbidden {
				status = http.StatusForbidden
			}
			c.JSON(status, gin.H{"error": err.Error()})
			return
		}
		token, err := authn.Sign(session)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "unable to create session"})
			return
		}
        authn.SetSessionCookie(c.Writer, token)
		redirectPath := "/"
		if session.TenantID == "" {
			redirectPath = "/settings"
		}
		redirectURL := strings.TrimRight(authn.FrontendURL(), "/") + redirectPath + "?signed_in=1"
		c.Redirect(http.StatusFound, redirectURL)
	}
}

func logoutHandler(authn *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		if authn != nil {
			authn.ClearSessionCookie(c.Writer)
		}
		c.JSON(http.StatusOK, gin.H{"ok": true})
	}
}

func meHandler(authn *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		session, ok := sessionFromContext(c)
		if !ok {
			info, _ := tenant.FromContext(c.Request.Context())
			c.JSON(http.StatusOK, gin.H{"tenant_id": info.ID, "role": info.Role})
			return
		}
		response := gin.H{
			"provider":   session.Provider,
			"email":      session.Email,
			"name":       session.Name,
			"avatar_url": session.AvatarURL,
			"tenant_id":  session.TenantID,
			"role":       session.Role,
		}
		if authn != nil {
			projects, err := authn.ResolveProjects(c.Request.Context(), session)
			if err == nil {
				if projects == nil {
					projects = []model.ProjectAccess{}
				}
				response["projects"] = projects
				response["needs_setup"] = len(projects) == 0
			}
		}
		c.JSON(http.StatusOK, response)
	}
}

func corsMiddleware(authn *auth.Manager) gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" && originAllowed(authn, origin) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Access-Control-Allow-Credentials", "true")
			c.Header("Vary", "Origin")
		}
		c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, Idempotency-Key, X-Tenant-ID, X-Tenant-Role")
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func originAllowed(authn *auth.Manager, origin string) bool {
	if authn == nil {
		return true
	}
	frontendURL, err := url.Parse(authn.FrontendURL())
	if err != nil {
		return false
	}
	requestOrigin, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return frontendURL.Scheme == requestOrigin.Scheme && frontendURL.Host == requestOrigin.Host
}
