package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/oyins/oddsvault/backend/internal/auth"
	"github.com/oyins/oddsvault/backend/internal/store"
)

const sessionTTL = 30 * 24 * time.Hour

// A profile photo is a small square: the client resizes before uploading, and
// the API refuses anything above this anyway.
const maxAvatarBytes = 512 * 1024

// loginLimiter throttles sign-in attempts per identifier, so one account cannot
// be guessed at speed even though the tunnel is public.
type loginLimiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

var loginAttempts = &loginLimiter{hits: map[string][]time.Time{}}

func (l *loginLimiter) allow(identifier string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := time.Now().Add(-15 * time.Minute)
	kept := make([]time.Time, 0, len(l.hits[identifier]))
	for _, at := range l.hits[identifier] {
		if at.After(cutoff) {
			kept = append(kept, at)
		}
	}
	if len(kept) >= 20 {
		l.hits[identifier] = kept
		return false
	}
	l.hits[identifier] = append(kept, time.Now())
	return true
}

func (l *loginLimiter) reset(identifier string) {
	l.mu.Lock()
	delete(l.hits, identifier)
	l.mu.Unlock()
}

type authUser struct {
	Username        string  `json:"username"`
	DisplayName     string  `json:"display_name"`
	Email           *string `json:"email"`
	Role            string  `json:"role"`
	HasPassword     bool    `json:"has_password"`
	CreatedAt       string  `json:"created_at"`
	AvatarUpdatedAt *string `json:"avatar_updated_at"`
	// PaperStake is the flat amount each paper pick is read at.
	PaperStake float64 `json:"paper_stake"`
}

func toAuthUser(u store.User) authUser {
	out := authUser{
		Username:    u.Username,
		DisplayName: u.DisplayName,
		Email:       u.Email,
		Role:        u.Role,
		HasPassword: u.HasPassword,
		CreatedAt:   u.CreatedAt.UTC().Format(time.RFC3339),
		PaperStake:  u.PaperStake,
	}
	if u.AvatarUpdatedAt != nil {
		formatted := u.AvatarUpdatedAt.UTC().Format(time.RFC3339)
		out.AvatarUpdatedAt = &formatted
	}
	return out
}

// bearerUser resolves the Authorization header to an active account. The
// second return value is the token hash, needed to revoke or to keep the
// current session when the password changes.
func (s *Server) bearerUser(r *http.Request) (store.User, string, bool) {
	header := r.Header.Get("Authorization")
	if !strings.HasPrefix(header, "Bearer ") {
		return store.User{}, "", false
	}
	token := strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	if token == "" {
		return store.User{}, "", false
	}
	hash := auth.TokenHash(token)
	user, err := store.NewImporter(s.pool, s.log).UserBySession(r.Context(), hash)
	if err != nil {
		return store.User{}, "", false
	}
	return user, hash, true
}

// handleLogin signs in with a username or email and a password. Unknown
// identifier, wrong password and password-less accounts all answer the same,
// so the endpoint cannot be used to enumerate people.
func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	var body struct {
		Identifier string `json:"identifier"`
		Password   string `json:"password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_body", "expected a JSON body")
		return
	}
	identifier := strings.TrimSpace(body.Identifier)
	if identifier == "" || body.Password == "" {
		writeError(w, r, http.StatusBadRequest, "missing_credentials", "enter your username or email and your password")
		return
	}
	if !loginAttempts.allow(strings.ToLower(identifier)) {
		writeError(w, r, http.StatusTooManyRequests, "rate_limited", "too many attempts; wait 15 minutes")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	user, hash, err := importer.UserByIdentifier(r.Context(), identifier)
	if errors.Is(err, store.ErrUserNotFound) || (err == nil && hash == "") {
		writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "username, email or password is wrong")
		return
	}
	if err != nil {
		s.log.ErrorContext(r.Context(), "login lookup", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "login_failed", "could not sign in")
		return
	}
	if !auth.Verify(hash, body.Password) {
		writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "username, email or password is wrong")
		return
	}
	token, tokenHash, err := auth.SessionToken()
	if err != nil {
		writeError(w, r, http.StatusInternalServerError, "login_failed", "could not sign in")
		return
	}
	expires := time.Now().Add(sessionTTL)
	if err := importer.CreateSession(r.Context(), user.ID, tokenHash, r.UserAgent(), expires); err != nil {
		s.log.ErrorContext(r.Context(), "create session", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "login_failed", "could not sign in")
		return
	}
	loginAttempts.reset(strings.ToLower(identifier))
	writeJSON(w, http.StatusOK, map[string]any{
		"token":      token,
		"expires_at": expires.UTC().Format(time.RFC3339),
		"user":       toAuthUser(user),
	})
}

// handleMe returns the signed-in account and its corner record.
func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	user, _, ok := s.bearerUser(r)
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "sign in to see your profile")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	profile, err := importer.ProfileByUsername(r.Context(), user.Username)
	if err != nil {
		s.log.ErrorContext(r.Context(), "profile", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "profile_failed", "could not read your record")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"user":    toAuthUser(user),
		"profile": publicProfileJSON(profile),
	})
}

// handleUpdateMe changes the account's own settings. Today that is the paper
// pick stake: a flat amount used only to read the paper record, never a real
// stake and never part of the bet journal.
func (s *Server) handleUpdateMe(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	user, _, ok := s.bearerUser(r)
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "sign in to change your settings")
		return
	}
	var body struct {
		PaperStake *float64 `json:"paper_stake"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048)).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_body", "expected a JSON body")
		return
	}
	if body.PaperStake == nil {
		writeError(w, r, http.StatusBadRequest, "invalid_body", "paper_stake is required")
		return
	}
	if *body.PaperStake <= 0 || *body.PaperStake > 1_000_000 {
		writeError(w, r, http.StatusBadRequest, "invalid_stake", "the stake must be between 0 and 1,000,000")
		return
	}
	if err := store.NewImporter(s.pool, s.log).SetPaperStake(r.Context(), user.ID, *body.PaperStake); err != nil {
		s.log.ErrorContext(r.Context(), "update me", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "save_failed", "could not save the stake")
		return
	}
	user.PaperStake = *body.PaperStake
	writeJSON(w, http.StatusOK, map[string]any{"user": toAuthUser(user)})
}

// handleLogout revokes the bearer token presented with the request.
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	_, hash, ok := s.bearerUser(r)
	if !ok {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if err := store.NewImporter(s.pool, s.log).DeleteSession(r.Context(), hash); err != nil {
		s.log.ErrorContext(r.Context(), "logout", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "logout_failed", "could not sign out")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePassword changes the signed-in account password.
func (s *Server) handlePassword(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	user, hash, ok := s.bearerUser(r)
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "sign in first")
		return
	}
	var body struct {
		Current string `json:"current_password"`
		Next    string `json:"new_password"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_body", "expected a JSON body")
		return
	}
	importer := store.NewImporter(s.pool, s.log)
	_, stored, err := importer.UserByIdentifier(r.Context(), user.Username)
	if err != nil || stored == "" || !auth.Verify(stored, body.Current) {
		writeError(w, r, http.StatusUnauthorized, "invalid_credentials", "current password is wrong")
		return
	}
	if len(body.Next) < 10 {
		writeError(w, r, http.StatusBadRequest, "weak_password", "use at least 10 characters")
		return
	}
	encoded, err := auth.Hash(body.Next)
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "weak_password", "could not set that password")
		return
	}
	if err := importer.SetPasswordHash(r.Context(), user.ID, encoded, hash); err != nil {
		s.log.ErrorContext(r.Context(), "password change", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "password_failed", "could not change the password")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUserProfile serves the public record behind a bettor name. The email is
// deliberately absent: it belongs to the account page, not to a shared link.
func (s *Server) handleUserProfile(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	username := strings.TrimSpace(r.PathValue("username"))
	if username == "" || len(username) > 32 {
		writeError(w, r, http.StatusBadRequest, "invalid_username", "invalid username")
		return
	}
	profile, err := store.NewImporter(s.pool, s.log).ProfileByUsername(r.Context(), username)
	if errors.Is(err, store.ErrUserNotFound) {
		writeError(w, r, http.StatusNotFound, "not_found", "no such profile")
		return
	}
	if err != nil {
		s.log.ErrorContext(r.Context(), "user profile", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "profile_failed", "could not read the profile")
		return
	}
	writeJSON(w, http.StatusOK, publicProfileJSON(profile))
}

func publicProfileJSON(p store.UserProfile) map[string]any {
	recent := make([]map[string]any, 0, len(p.Recent))
	for _, leg := range p.Recent {
		item := map[string]any{
			"event":  leg.Event,
			"side":   leg.Side,
			"line":   leg.Line,
			"odds":   leg.Odds,
			"status": leg.Status,
		}
		if leg.PlacedAt != nil {
			item["placed_at"] = leg.PlacedAt.UTC().Format(time.RFC3339)
		}
		recent = append(recent, item)
	}
	return map[string]any{
		"username":     p.Username,
		"display_name": p.DisplayName,
		"role":         p.Role,
		"member_since": p.CreatedAt.UTC().Format(time.RFC3339),
		"bets":         p.Bets,
		"corner_legs":  p.CornerLegs,
		"won":          p.Won,
		"lost":         p.Lost,
		"void":         p.Void,
		"pending":      p.Pending,
		"stake":        p.Stake,
		"profit_loss":  p.ProfitLoss,
		"recent":       recent,
	}
}

// handleAvatarUpload stores the square image the profile page already resized.
// It sniffs the bytes instead of trusting the browser's content type.
func (s *Server) handleAvatarUpload(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	user, _, ok := s.bearerUser(r)
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "sign in to change your photo")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxAvatarBytes+4096)
	if err := r.ParseMultipartForm(maxAvatarBytes); err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_upload", "send one image under 512 KB")
		return
	}
	file, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_upload", "the image field is missing")
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxAvatarBytes+1))
	if err != nil {
		writeError(w, r, http.StatusBadRequest, "invalid_upload", "could not read the image")
		return
	}
	if len(data) == 0 {
		writeError(w, r, http.StatusBadRequest, "invalid_upload", "the image is empty")
		return
	}
	if len(data) > maxAvatarBytes {
		writeError(w, r, http.StatusBadRequest, "too_large", "keep the image under 512 KB")
		return
	}
	mime := http.DetectContentType(data)
	switch mime {
	case "image/jpeg", "image/png", "image/webp":
	default:
		writeError(w, r, http.StatusBadRequest, "invalid_type", "use a JPEG, PNG or WebP image")
		return
	}
	at, err := store.NewImporter(s.pool, s.log).SetUserAvatar(r.Context(), user.ID, mime, data)
	if err != nil {
		s.log.ErrorContext(r.Context(), "avatar upload", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "save_failed", "could not save the photo")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"avatar_updated_at": at.UTC().Format(time.RFC3339),
	})
}

// handleAvatarDelete removes the signed-in account's photo.
func (s *Server) handleAvatarDelete(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	user, _, ok := s.bearerUser(r)
	if !ok {
		writeError(w, r, http.StatusUnauthorized, "unauthorized", "sign in to change your photo")
		return
	}
	if err := store.NewImporter(s.pool, s.log).ClearUserAvatar(r.Context(), user.ID); err != nil {
		s.log.ErrorContext(r.Context(), "avatar delete", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "save_failed", "could not remove the photo")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handleUserAvatar serves a public profile photo. The URL carries the version,
// so it can be cached; a missing photo answers 404 rather than a placeholder.
func (s *Server) handleUserAvatar(w http.ResponseWriter, r *http.Request) {
	if s.pool == nil {
		writeError(w, r, http.StatusServiceUnavailable, "not_ready", "database is not configured")
		return
	}
	username := strings.TrimSpace(r.PathValue("username"))
	if username == "" || len(username) > 32 {
		writeError(w, r, http.StatusBadRequest, "invalid_username", "invalid username")
		return
	}
	mime, data, _, err := store.NewImporter(s.pool, s.log).UserAvatar(r.Context(), username)
	if errors.Is(err, store.ErrAvatarMissing) || errors.Is(err, store.ErrUserNotFound) {
		writeError(w, r, http.StatusNotFound, "not_found", "no photo for that profile")
		return
	}
	if err != nil {
		s.log.ErrorContext(r.Context(), "avatar read", "error", err.Error())
		writeError(w, r, http.StatusInternalServerError, "read_failed", "could not read the photo")
		return
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
