package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// User is one person who records bets or paper picks.
type User struct {
	ID          int64
	Username    string
	Email       *string
	DisplayName string
	Role        string
	HasPassword bool
	// PaperStake is the flat amount the account wants each paper pick read at.
	PaperStake float64
	CreatedAt  time.Time
	// AvatarUpdatedAt is the cache-busting version, nil when there is no photo.
	AvatarUpdatedAt *time.Time
}

// ErrUserNotFound is returned when an identifier matches no active account.
var ErrUserNotFound = errors.New("user not found")

// ErrSessionInvalid means the bearer token is unknown or expired.
var ErrSessionInvalid = errors.New("session invalid")

// UserByIdentifier finds an active account by username or email, case
// insensitive, and returns the stored password hash for verification.
func (im *Importer) UserByIdentifier(ctx context.Context, identifier string) (User, string, error) {
	var out User
	var hash *string
	err := im.pool.QueryRow(ctx, `
		SELECT id, username, email, display_name, role, password_hash, created_at, avatar_updated_at, paper_stake
		FROM users
		WHERE is_active
		  AND (lower(username) = lower($1) OR lower(coalesce(email, '')) = lower($1))
		LIMIT 1`, identifier).
		Scan(&out.ID, &out.Username, &out.Email, &out.DisplayName, &out.Role, &hash, &out.CreatedAt, &out.AvatarUpdatedAt, &out.PaperStake)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, "", ErrUserNotFound
	}
	if err != nil {
		return User{}, "", fmt.Errorf("load user: %w", err)
	}
	out.HasPassword = hash != nil
	if hash == nil {
		return out, "", nil
	}
	return out, *hash, nil
}

// CreateSession stores a hashed bearer token for one login.
func (im *Importer) CreateSession(ctx context.Context, userID int64, tokenHash, userAgent string, expiresAt time.Time) error {
	_, err := im.pool.Exec(ctx, `
		INSERT INTO user_sessions (user_id, token_hash, expires_at, user_agent)
		VALUES ($1, $2, $3, NULLIF($4, ''))`, userID, tokenHash, expiresAt, userAgent)
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

// UserBySession resolves a bearer token hash to its active account.
func (im *Importer) UserBySession(ctx context.Context, tokenHash string) (User, error) {
	var out User
	var hash *string
	err := im.pool.QueryRow(ctx, `
		SELECT u.id, u.username, u.email, u.display_name, u.role, u.password_hash, u.created_at, u.avatar_updated_at, u.paper_stake
		FROM user_sessions s
		JOIN users u ON u.id = s.user_id AND u.is_active
		WHERE s.token_hash = $1 AND s.expires_at > now()
		LIMIT 1`, tokenHash).
		Scan(&out.ID, &out.Username, &out.Email, &out.DisplayName, &out.Role, &hash, &out.CreatedAt, &out.AvatarUpdatedAt, &out.PaperStake)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrSessionInvalid
	}
	if err != nil {
		return User{}, fmt.Errorf("load session: %w", err)
	}
	out.HasPassword = hash != nil
	// Best effort: a failed touch must not fail the request.
	_, _ = im.pool.Exec(ctx, `UPDATE user_sessions SET last_seen_at = now() WHERE token_hash = $1`, tokenHash)
	return out, nil
}

// DeleteSession revokes one bearer token.
func (im *Importer) DeleteSession(ctx context.Context, tokenHash string) error {
	if _, err := im.pool.Exec(ctx, `DELETE FROM user_sessions WHERE token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

// SetPasswordHash replaces a user's password and revokes every other session,
// so a password change signs out the other devices.
func (im *Importer) SetPasswordHash(ctx context.Context, userID int64, hash, keepTokenHash string) error {
	tx, err := im.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `UPDATE users SET password_hash = $2, updated_at = now() WHERE id = $1`, userID, hash); err != nil {
		return fmt.Errorf("set password: %w", err)
	}
	if _, err = tx.Exec(ctx, `
		DELETE FROM user_sessions
		WHERE user_id = $1 AND ($2 = '' OR token_hash <> $2)`, userID, keepTokenHash); err != nil {
		return fmt.Errorf("set password sessions: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return fmt.Errorf("set password commit: %w", err)
	}
	return nil
}

// UserProfile is the account plus the corner record that hangs off its
// attribution string. Emails are never part of a public profile.
type UserProfile struct {
	Username        string
	DisplayName     string
	Role            string
	CreatedAt       time.Time
	AvatarUpdatedAt *time.Time
	Bets            int
	CornerLegs      int
	Won             int
	Lost            int
	Void            int
	Pending         int
	Stake           float64
	ProfitLoss      float64
	Recent          []UserLeg
}

// UserLeg is one recent corner leg for the profile page.
type UserLeg struct {
	Event    string
	Side     string
	Line     float64
	Odds     float64
	Status   string
	PlacedAt *time.Time
}

// ProfileByUsername returns the public record for an attribution name.
func (im *Importer) ProfileByUsername(ctx context.Context, username string) (UserProfile, error) {
	var out UserProfile
	err := im.pool.QueryRow(ctx, `
		SELECT username, display_name, role, created_at, avatar_updated_at
		FROM users WHERE lower(username) = lower($1) AND is_active`, username).
		Scan(&out.Username, &out.DisplayName, &out.Role, &out.CreatedAt, &out.AvatarUpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return UserProfile{}, ErrUserNotFound
	}
	if err != nil {
		return UserProfile{}, fmt.Errorf("load profile: %w", err)
	}

	if err := im.pool.QueryRow(ctx, `
		SELECT count(*), coalesce(sum(stake), 0)::float8, coalesce(sum(profit_loss), 0)::float8
		FROM personal_bets WHERE placed_by = $1`, out.Username).
		Scan(&out.Bets, &out.Stake, &out.ProfitLoss); err != nil {
		return UserProfile{}, fmt.Errorf("profile bets: %w", err)
	}

	if err := im.pool.QueryRow(ctx, `
		SELECT count(*),
		       count(*) FILTER (WHERE l.leg_status = 'won'),
		       count(*) FILTER (WHERE l.leg_status = 'lost'),
		       count(*) FILTER (WHERE l.leg_status = 'void'),
		       count(*) FILTER (WHERE l.leg_status = 'pending')
		FROM personal_bet_legs l
		JOIN personal_bets b ON b.id = l.personal_bet_id
		WHERE b.placed_by = $1 AND l.market_family = 'corners_total'`, out.Username).
		Scan(&out.CornerLegs, &out.Won, &out.Lost, &out.Void, &out.Pending); err != nil {
		return UserProfile{}, fmt.Errorf("profile legs: %w", err)
	}

	// The imported slip text is noisy, so prefer the linked event's team names
	// and fall back to the raw line only when the leg was never matched.
	rows, err := im.pool.Query(ctx, `
		SELECT coalesce(
		         nullif(trim(h.name || ' v ' || a.name), ''),
		         nullif(trim(l.event_raw), ''),
		         'unmatched leg'
		       ),
		       coalesce(l.market_side, ''),
		       coalesce(l.market_line, 0)::float8, coalesce(l.odds_taken, 0)::float8,
		       l.leg_status, b.placed_at
		FROM personal_bet_legs l
		JOIN personal_bets b ON b.id = l.personal_bet_id
		LEFT JOIN events e ON e.id = l.event_id
		LEFT JOIN event_participants hp ON hp.event_id = e.id AND hp.role = 'home'
		LEFT JOIN teams h ON h.id = hp.team_id
		LEFT JOIN event_participants ap ON ap.event_id = e.id AND ap.role = 'away'
		LEFT JOIN teams a ON a.id = ap.team_id
		WHERE b.placed_by = $1 AND l.market_family = 'corners_total'
		ORDER BY b.placed_at DESC NULLS LAST, l.id DESC
		LIMIT 8`, out.Username)
	if err != nil {
		return UserProfile{}, fmt.Errorf("profile recent: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var leg UserLeg
		if err := rows.Scan(&leg.Event, &leg.Side, &leg.Line, &leg.Odds, &leg.Status, &leg.PlacedAt); err != nil {
			return UserProfile{}, err
		}
		out.Recent = append(out.Recent, leg)
	}
	return out, rows.Err()
}

// ErrAvatarMissing means the account exists but has no profile photo.
var ErrAvatarMissing = errors.New("avatar missing")

// SetUserAvatar stores a validated, already-small square image.
func (im *Importer) SetUserAvatar(ctx context.Context, userID int64, mime string, data []byte) (time.Time, error) {
	var at time.Time
	err := im.pool.QueryRow(ctx, `
		UPDATE users
		SET avatar = $2, avatar_mime = $3, avatar_updated_at = now(), updated_at = now()
		WHERE id = $1
		RETURNING avatar_updated_at`, userID, data, mime).Scan(&at)
	if err != nil {
		return time.Time{}, fmt.Errorf("set avatar: %w", err)
	}
	return at, nil
}

// ClearUserAvatar removes the profile photo.
func (im *Importer) ClearUserAvatar(ctx context.Context, userID int64) error {
	if _, err := im.pool.Exec(ctx, `
		UPDATE users
		SET avatar = NULL, avatar_mime = NULL, avatar_updated_at = NULL, updated_at = now()
		WHERE id = $1`, userID); err != nil {
		return fmt.Errorf("clear avatar: %w", err)
	}
	return nil
}

// UserAvatar returns the stored bytes for the public avatar endpoint.
func (im *Importer) UserAvatar(ctx context.Context, username string) (string, []byte, time.Time, error) {
	var mime *string
	var data []byte
	var at *time.Time
	err := im.pool.QueryRow(ctx, `
		SELECT avatar_mime, avatar, avatar_updated_at
		FROM users
		WHERE lower(username) = lower($1) AND is_active AND avatar IS NOT NULL`, username).
		Scan(&mime, &data, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, time.Time{}, ErrAvatarMissing
	}
	if err != nil {
		return "", nil, time.Time{}, fmt.Errorf("load avatar: %w", err)
	}
	if mime == nil || at == nil || len(data) == 0 {
		return "", nil, time.Time{}, ErrAvatarMissing
	}
	return *mime, data, *at, nil
}

// SetPaperStake stores the flat amount the account reads each paper pick at.
func (im *Importer) SetPaperStake(ctx context.Context, userID int64, amount float64) error {
	if amount <= 0 || amount > 1_000_000 {
		return fmt.Errorf("paper stake out of range")
	}
	if _, err := im.pool.Exec(ctx, `UPDATE users SET paper_stake = $2 WHERE id = $1`, userID, amount); err != nil {
		return fmt.Errorf("set paper stake: %w", err)
	}
	return nil
}
