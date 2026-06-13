package auth

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"codily/internal/model"
	"codily/internal/tenant"
)

const stateCookieName = "codily_oauth_state"

var (
	ErrUnauthorized = errors.New("unauthorized")
	ErrForbidden    = errors.New("forbidden")
)

type Config struct {
	Enabled            bool
	SessionSecret      string
	CookieName         string
	PublicURL          string
	FrontendURL        string
	AllowedUsers       string
	GitHubClientID     string
	GitHubClientSecret string
	GCPClientID        string
	GCPClientSecret    string
}

type AccessResolver interface {
	ResolveAccess(ctx context.Context, provider, subject, email string) ([]model.ProjectAccess, error)
}

type Manager struct {
	cfg          Config
	client       *http.Client
	allowedUsers map[string]tenant.Info
	resolver     AccessResolver
}

type Session struct {
	Provider  string      `json:"provider"`
	Subject   string      `json:"subject"`
	Email     string      `json:"email,omitempty"`
	Name      string      `json:"name,omitempty"`
	AvatarURL string      `json:"avatar_url,omitempty"`
	TenantID  string      `json:"tenant_id"`
	Role      tenant.Role `json:"role"`
	ExpiresAt int64       `json:"expires_at"`
}

type User struct {
	Provider  string
	Subject   string
	Email     string
	Name      string
	AvatarURL string
}

func NewManager(cfg Config, resolver AccessResolver) (*Manager, error) {
	if cfg.CookieName == "" {
		cfg.CookieName = "codily_session"
	}
	if cfg.PublicURL == "" {
		cfg.PublicURL = "http://localhost:55221"
	}
	if cfg.FrontendURL == "" {
		cfg.FrontendURL = "http://localhost:3001"
	}
	m := &Manager{
		cfg:          cfg,
		client:       &http.Client{Timeout: 10 * time.Second},
		allowedUsers: parseAllowedUsers(cfg.AllowedUsers),
		resolver:     resolver,
	}
	if cfg.Enabled && resolver == nil && len(m.allowedUsers) == 0 {
		return nil, fmt.Errorf("AUTH_ALLOWED_USERS must include at least one provider identity or email mapping when no org store is configured")
	}
	return m, nil
}

func (m *Manager) Enabled() bool {
	return m != nil && m.cfg.Enabled
}

func (m *Manager) LoginURL(provider, state string) (string, error) {
	p, err := m.provider(provider)
	if err != nil {
		return "", err
	}
	q := url.Values{}
	q.Set("client_id", p.clientID)
	q.Set("redirect_uri", m.callbackURL(provider))
	q.Set("response_type", "code")
	q.Set("scope", strings.Join(p.scopes, " "))
	q.Set("state", state)
	return p.authURL + "?" + q.Encode(), nil
}

func (m *Manager) Exchange(ctx context.Context, provider, code string) (*Session, error) {
	p, err := m.provider(provider)
	if err != nil {
		return nil, err
	}
	form := url.Values{}
	form.Set("client_id", p.clientID)
	form.Set("client_secret", p.clientSecret)
	form.Set("code", code)
	form.Set("redirect_uri", m.callbackURL(provider))
	form.Set("grant_type", "authorization_code")

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("oauth token exchange failed: %s", strings.TrimSpace(string(body)))
	}

	var token struct {
		AccessToken string `json:"access_token"`
		TokenType   string `json:"token_type"`
	}
	if err := json.Unmarshal(body, &token); err != nil {
		return nil, err
	}
	if token.AccessToken == "" {
		return nil, fmt.Errorf("oauth provider returned no access token")
	}

	user, err := m.fetchUser(ctx, p.name, token.AccessToken)
	if err != nil {
		return nil, err
	}

	session := &Session{
		Provider:  user.Provider,
		Subject:   user.Subject,
		Email:     user.Email,
		Name:      user.Name,
		AvatarURL: user.AvatarURL,
		ExpiresAt: time.Now().Add(24 * time.Hour).Unix(),
	}

	if m.resolver != nil {
		access, err := m.resolver.ResolveAccess(ctx, user.Provider, user.Subject, user.Email)
		if err != nil {
			return nil, err
		}
		if len(access) > 0 {
			session.TenantID = access[0].TenantID
			session.Role = access[0].Role
		}
		return session, nil
	}

	info, ok := m.allowedTenant(user)
	if !ok {
		return nil, ErrForbidden
	}
	session.TenantID = info.ID
	session.Role = info.Role
	return session, nil
}

func (m *Manager) Sign(s *Session) (string, error) {
	payload, err := json.Marshal(s)
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	sig := sign(encoded, m.cfg.SessionSecret)
	return encoded + "." + sig, nil
}

func (m *Manager) Verify(token string) (*Session, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 || !validSignature(parts[0], parts[1], m.cfg.SessionSecret) {
		return nil, ErrUnauthorized
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, ErrUnauthorized
	}
	var session Session
	if err := json.Unmarshal(payload, &session); err != nil {
		return nil, ErrUnauthorized
	}
	if session.ExpiresAt <= time.Now().Unix() {
		return nil, ErrUnauthorized
	}
	return &session, nil
}

func (m *Manager) ResolveProjects(ctx context.Context, session *Session) ([]model.ProjectAccess, error) {
	if m.resolver == nil || session == nil {
		return nil, nil
	}
	return m.resolver.ResolveAccess(ctx, session.Provider, session.Subject, session.Email)
}

func (m *Manager) SelectTenant(ctx context.Context, session *Session, tenantID string) (*Session, error) {
	tenantID = tenant.NormalizeID(tenantID)
	if tenantID == "" {
		return nil, fmt.Errorf("invalid tenant id")
	}
	access, err := m.ResolveProjects(ctx, session)
	if err != nil {
		return nil, err
	}
	for _, item := range access {
		if item.TenantID == tenantID {
			updated := *session
			updated.TenantID = item.TenantID
			updated.Role = item.Role
			return &updated, nil
		}
	}
	return nil, ErrForbidden
}

func (m *Manager) WithTenant(session *Session, tenantID string, role tenant.Role) *Session {
	if session == nil {
		return nil
	}
	updated := *session
	updated.TenantID = tenant.NormalizeID(tenantID)
	updated.Role = role
	return &updated
}

func (m *Manager) ReadSession(r *http.Request) (*Session, error) {
	if v := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(v), "bearer ") {
		return m.Verify(strings.TrimSpace(v[7:]))
	}
	cookie, err := r.Cookie(m.cfg.CookieName)
	if err != nil {
		return nil, ErrUnauthorized
	}
	return m.Verify(cookie.Value)
}

func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     m.cfg.CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(m.cfg.PublicURL, "https://"),
		MaxAge:   int((24 * time.Hour).Seconds()),
	})
}

func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     m.cfg.CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(m.cfg.PublicURL, "https://"),
		MaxAge:   -1,
	})
}

func NewState() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

func SetStateCookie(w http.ResponseWriter, publicURL, state string) {
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    state,
		Path:     "/auth",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(publicURL, "https://"),
		MaxAge:   int((10 * time.Minute).Seconds()),
	})
}

func ValidateStateCookie(w http.ResponseWriter, r *http.Request, publicURL, state string) bool {
	cookie, err := r.Cookie(stateCookieName)
	if err != nil || state == "" || !hmac.Equal([]byte(cookie.Value), []byte(state)) {
		return false
	}
	http.SetCookie(w, &http.Cookie{
		Name:     stateCookieName,
		Value:    "",
		Path:     "/auth",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   strings.HasPrefix(publicURL, "https://"),
		MaxAge:   -1,
	})
	return true
}

func (m *Manager) FrontendURL() string {
	return m.cfg.FrontendURL
}

func (m *Manager) PublicURL() string {
	return m.cfg.PublicURL
}

type providerConfig struct {
	name         string
	clientID     string
	clientSecret string
	authURL      string
	tokenURL     string
	scopes       []string
}

func (m *Manager) provider(name string) (providerConfig, error) {
	switch strings.ToLower(name) {
	case "github":
		if m.cfg.GitHubClientID == "" || m.cfg.GitHubClientSecret == "" {
			return providerConfig{}, fmt.Errorf("github oauth is not configured")
		}
		return providerConfig{
			name:         "github",
			clientID:     m.cfg.GitHubClientID,
			clientSecret: m.cfg.GitHubClientSecret,
			authURL:      "https://github.com/login/oauth/authorize",
			tokenURL:     "https://github.com/login/oauth/access_token",
			scopes:       []string{"read:user", "user:email"},
		}, nil
	case "gcp", "google":
		if m.cfg.GCPClientID == "" || m.cfg.GCPClientSecret == "" {
			return providerConfig{}, fmt.Errorf("gcp oauth is not configured")
		}
		return providerConfig{
			name:         "gcp",
			clientID:     m.cfg.GCPClientID,
			clientSecret: m.cfg.GCPClientSecret,
			authURL:      "https://accounts.google.com/o/oauth2/v2/auth",
			tokenURL:     "https://oauth2.googleapis.com/token",
			scopes:       []string{"openid", "email", "profile"},
		}, nil
	default:
		return providerConfig{}, fmt.Errorf("unsupported oauth provider %q", name)
	}
}

func (m *Manager) callbackURL(provider string) string {
	return strings.TrimRight(m.cfg.PublicURL, "/") + "/auth/" + provider + "/callback"
}

func (m *Manager) allowedTenant(user *User) (tenant.Info, bool) {
	keys := []string{
		strings.ToLower(user.Provider + ":" + user.Subject),
		strings.ToLower(user.Email),
		"*",
	}
	for _, key := range keys {
		if key == "" {
			continue
		}
		if info, ok := m.allowedUsers[key]; ok {
			return info, true
		}
	}
	return tenant.Info{}, false
}

func parseAllowedUsers(raw string) map[string]tenant.Info {
	out := map[string]tenant.Info{}
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) != 2 {
			continue
		}
		target := strings.SplitN(parts[1], ":", 2)
		if len(target) != 2 {
			continue
		}
		tenantID := tenant.NormalizeID(target[0])
		role := tenant.NormalizeRole(target[1])
		if tenantID == "" {
			continue
		}
		out[strings.ToLower(strings.TrimSpace(parts[0]))] = tenant.Info{ID: tenantID, Role: role}
	}
	return out
}

func sign(payload, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func validSignature(payload, got, secret string) bool {
	expected := sign(payload, secret)
	return hmac.Equal([]byte(expected), []byte(got))
}

func (m *Manager) fetchUser(ctx context.Context, provider, accessToken string) (*User, error) {
	switch provider {
	case "github":
		return m.fetchGitHubUser(ctx, accessToken)
	case "gcp":
		return m.fetchGCPUser(ctx, accessToken)
	default:
		return nil, fmt.Errorf("unsupported oauth provider %q", provider)
	}
}

func (m *Manager) fetchGitHubUser(ctx context.Context, accessToken string) (*User, error) {
	var gh struct {
		ID        int64  `json:"id"`
		Login     string `json:"login"`
		Name      string `json:"name"`
		Email     string `json:"email"`
		AvatarURL string `json:"avatar_url"`
	}
	if err := m.getJSON(ctx, "https://api.github.com/user", accessToken, &gh); err != nil {
		return nil, err
	}
	email := strings.TrimSpace(gh.Email)
	if email == "" {
		email = m.fetchGitHubPrimaryEmail(ctx, accessToken)
	}
	return &User{
		Provider:  "github",
		Subject:   strconv.FormatInt(gh.ID, 10),
		Email:     strings.ToLower(email),
		Name:      firstNonEmpty(gh.Name, gh.Login),
		AvatarURL: gh.AvatarURL,
	}, nil
}

func (m *Manager) fetchGitHubPrimaryEmail(ctx context.Context, accessToken string) string {
	var emails []struct {
		Email    string `json:"email"`
		Primary  bool   `json:"primary"`
		Verified bool   `json:"verified"`
	}
	if err := m.getJSON(ctx, "https://api.github.com/user/emails", accessToken, &emails); err != nil {
		return ""
	}
	for _, item := range emails {
		if item.Primary && item.Verified {
			return strings.ToLower(item.Email)
		}
	}
	return ""
}

func (m *Manager) fetchGCPUser(ctx context.Context, accessToken string) (*User, error) {
	var gcp struct {
		Subject   string `json:"sub"`
		Email     string `json:"email"`
		Name      string `json:"name"`
		Picture   string `json:"picture"`
	}
	if err := m.getJSON(ctx, "https://openidconnect.googleapis.com/v1/userinfo", accessToken, &gcp); err != nil {
		return nil, err
	}
	return &User{
		Provider:  "gcp",
		Subject:   gcp.Subject,
		Email:     strings.ToLower(gcp.Email),
		Name:      gcp.Name,
		AvatarURL: gcp.Picture,
	}, nil
}

func (m *Manager) getJSON(ctx context.Context, endpoint, accessToken string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, bytes.NewReader(nil))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	req.Header.Set("Accept", "application/json")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode >= 300 {
		return fmt.Errorf("oauth user lookup failed: %s", strings.TrimSpace(string(body)))
	}
	return json.Unmarshal(body, out)
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}
