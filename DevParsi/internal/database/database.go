package database

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotFound = errors.New("not found")

type Store struct {
	pool *pgxpool.Pool
}

type User struct {
	ID              int64
	FirstName       string
	Username        string
	DisplayName     string
	AnonymousLink   string
	PrivacyAccepted bool
	IsAdmin         bool
	IsBanned        bool
	CreatedAt       time.Time
}

type Message struct {
	ID         int64
	SenderID   int64
	ReceiverID int64
	Text       string
	IsReply    bool
	CreatedAt  time.Time
}

type Conversation struct {
	PeerID       int64
	PeerName     string
	PeerUsername string
	Text         string
	IsReply      bool
	CreatedAt    time.Time
}

type Link struct {
	ID        int64
	UserID    int64
	LinkCode  string
	IsPremium bool
	ExpiresAt *time.Time
	IsActive  bool
	CreatedAt time.Time
}

type Ad struct {
	ID        int64
	UserID    int64
	AdText    string
	MediaID   string
	MediaType string
	CreatedAt time.Time
	ExpiresAt *time.Time
	Status    string
}

type Payment struct {
	ID           int64
	UserID       int64
	Amount       int64
	Type         string
	Status       string
	InvoiceToken string
	CreatedAt    time.Time
}

type Stats struct {
	Users   int64
	Links   int64
	Ads     int64
	Revenue int64
}

func New(ctx context.Context, url string) (*Store, error) {
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, err
	}
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	store := &Store{pool: pool}
	if err := store.Migrate(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := store.SeedDefaults(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Migrate(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, schema)
	return err
}

func (s *Store) SeedDefaults(ctx context.Context) error {
	for key, value := range defaultSettings() {
		_, err := s.pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ($1, $2) ON CONFLICT (key) DO NOTHING`, key, value)
		if err != nil {
			return err
		}
	}
	return nil
}

func normalizeError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

const userColumns = `id, first_name, username, display_name, anonymous_link, privacy_accepted, is_admin, is_banned, created_at`

func scanUser(row pgx.Row) (*User, error) {
	var user User
	err := row.Scan(&user.ID, &user.FirstName, &user.Username, &user.DisplayName, &user.AnonymousLink, &user.PrivacyAccepted, &user.IsAdmin, &user.IsBanned, &user.CreatedAt)
	if err != nil {
		return nil, normalizeError(err)
	}
	return &user, nil
}

func (s *Store) EnsureUser(ctx context.Context, id int64, firstName, username string) (*User, error) {
	row := s.pool.QueryRow(ctx, `INSERT INTO users (id, first_name, username) VALUES ($1, $2, $3)
ON CONFLICT (id) DO UPDATE SET first_name = EXCLUDED.first_name, username = EXCLUDED.username
RETURNING `+userColumns, id, firstName, username)
	return scanUser(row)
}

func (s *Store) User(ctx context.Context, id int64) (*User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE id = $1`, id)
	return scanUser(row)
}

func (s *Store) UserByUsername(ctx context.Context, username string) (*User, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+userColumns+` FROM users WHERE LOWER(username) = LOWER($1) ORDER BY created_at DESC LIMIT 1`, strings.TrimSpace(username))
	return scanUser(row)
}

func (s *Store) AcceptPrivacy(ctx context.Context, id int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET privacy_accepted = TRUE WHERE id = $1`, id)
	return err
}

func (s *Store) SetDisplayName(ctx context.Context, id int64, name string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET display_name = $2 WHERE id = $1`, id, name)
	return err
}

func (s *Store) SetAnonymousLink(ctx context.Context, id int64, link string) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET anonymous_link = $2 WHERE id = $1`, id, link)
	return err
}

func (s *Store) SetAdmin(ctx context.Context, id int64, admin bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET is_admin = $2 WHERE id = $1`, id, admin)
	return err
}

func (s *Store) SetBanned(ctx context.Context, id int64, banned bool) error {
	_, err := s.pool.Exec(ctx, `UPDATE users SET is_banned = $2 WHERE id = $1`, id, banned)
	return err
}

func (s *Store) SearchUsers(ctx context.Context, query string) ([]User, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	if id, err := strconv.ParseInt(query, 10, 64); err == nil {
		user, err := s.User(ctx, id)
		if err != nil {
			return nil, err
		}
		return []User{*user}, nil
	}
	pattern := "%" + strings.TrimPrefix(query, "@") + "%"
	rows, err := s.pool.Query(ctx, `SELECT `+userColumns+` FROM users
WHERE username ILIKE $1 OR display_name ILIKE $1
ORDER BY created_at DESC LIMIT 20`, pattern)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := make([]User, 0, 20)
	for rows.Next() {
		var user User
		if err := rows.Scan(&user.ID, &user.FirstName, &user.Username, &user.DisplayName, &user.AnonymousLink, &user.PrivacyAccepted, &user.IsAdmin, &user.IsBanned, &user.CreatedAt); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

func (s *Store) SeedAdmins(ctx context.Context, ids []int64) error {
	for _, id := range ids {
		_, err := s.pool.Exec(ctx, `INSERT INTO users (id, first_name, is_admin) VALUES ($1, '', TRUE)
ON CONFLICT (id) DO UPDATE SET is_admin = TRUE`, id)
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) AdminIDs(ctx context.Context) ([]int64, error) {
	rows, err := s.pool.Query(ctx, `SELECT id FROM users WHERE is_admin = TRUE`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := make([]int64, 0)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) Stats(ctx context.Context) (*Stats, error) {
	stats := &Stats{}
	err := s.pool.QueryRow(ctx, `SELECT
(SELECT COUNT(*) FROM users),
(SELECT COUNT(*) FROM links WHERE is_active = TRUE),
(SELECT COUNT(*) FROM ads WHERE status = 'active' AND expires_at > NOW()),
(SELECT COALESCE(SUM(amount), 0) FROM payments WHERE status = 'paid')`).Scan(&stats.Users, &stats.Links, &stats.Ads, &stats.Revenue)
	if err != nil {
		return nil, err
	}
	return stats, nil
}

func (s *Store) Setting(ctx context.Context, key string) (string, error) {
	var value string
	err := s.pool.QueryRow(ctx, `SELECT value FROM settings WHERE key = $1`, key).Scan(&value)
	if err != nil {
		return "", normalizeError(err)
	}
	return value, nil
}

func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO settings (key, value) VALUES ($1, $2)
ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`, key, value)
	return err
}

func (s *Store) AddMessage(ctx context.Context, senderID, receiverID int64, text string, isReply bool) (*Message, error) {
	var message Message
	err := s.pool.QueryRow(ctx, `INSERT INTO messages (sender_id, receiver_id, text, is_reply) VALUES ($1, $2, $3, $4)
RETURNING id, sender_id, receiver_id, text, is_reply, created_at`, senderID, receiverID, text, isReply).
		Scan(&message.ID, &message.SenderID, &message.ReceiverID, &message.Text, &message.IsReply, &message.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &message, nil
}

func (s *Store) Message(ctx context.Context, id int64) (*Message, error) {
	var message Message
	err := s.pool.QueryRow(ctx, `SELECT id, sender_id, receiver_id, text, is_reply, created_at FROM messages WHERE id = $1`, id).
		Scan(&message.ID, &message.SenderID, &message.ReceiverID, &message.Text, &message.IsReply, &message.CreatedAt)
	if err != nil {
		return nil, normalizeError(err)
	}
	return &message, nil
}

func (s *Store) Conversation(ctx context.Context, userID, peerID int64) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, sender_id, receiver_id, text, is_reply, created_at FROM (
    SELECT id, sender_id, receiver_id, text, is_reply, created_at FROM messages
    WHERE (sender_id = $1 AND receiver_id = $2) OR (sender_id = $2 AND receiver_id = $1)
    ORDER BY created_at DESC, id DESC LIMIT 30
) recent ORDER BY created_at ASC, id ASC`, userID, peerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	messages := make([]Message, 0, 30)
	for rows.Next() {
		var message Message
		if err := rows.Scan(&message.ID, &message.SenderID, &message.ReceiverID, &message.Text, &message.IsReply, &message.CreatedAt); err != nil {
			return nil, err
		}
		messages = append(messages, message)
	}
	return messages, rows.Err()
}

func (s *Store) Conversations(ctx context.Context, userID int64) ([]Conversation, error) {
	rows, err := s.pool.Query(ctx, `WITH pairs AS (
    SELECT CASE WHEN sender_id = $1 THEN receiver_id ELSE sender_id END AS peer_id, id, text, is_reply, created_at
    FROM messages WHERE sender_id = $1 OR receiver_id = $1
), ranked AS (
    SELECT *, ROW_NUMBER() OVER (PARTITION BY peer_id ORDER BY created_at DESC, id DESC) AS position FROM pairs
)
SELECT ranked.peer_id, COALESCE(users.display_name, ''), COALESCE(users.username, ''), ranked.text, ranked.is_reply, ranked.created_at
FROM ranked LEFT JOIN users ON users.id = ranked.peer_id
WHERE ranked.position = 1
ORDER BY ranked.created_at DESC LIMIT 30`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	conversations := make([]Conversation, 0, 30)
	for rows.Next() {
		var conversation Conversation
		if err := rows.Scan(&conversation.PeerID, &conversation.PeerName, &conversation.PeerUsername, &conversation.Text, &conversation.IsReply, &conversation.CreatedAt); err != nil {
			return nil, err
		}
		conversations = append(conversations, conversation)
	}
	return conversations, rows.Err()
}

func scanLink(row pgx.Row) (*Link, error) {
	var link Link
	err := row.Scan(&link.ID, &link.UserID, &link.LinkCode, &link.IsPremium, &link.ExpiresAt, &link.IsActive, &link.CreatedAt)
	if err != nil {
		return nil, normalizeError(err)
	}
	return &link, nil
}

const linkColumns = `id, user_id, link_code, is_premium, expires_at, is_active, created_at`

func (s *Store) ActiveLink(ctx context.Context, userID int64, premium bool) (*Link, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+linkColumns+` FROM links
WHERE user_id = $1 AND is_premium = $2 AND is_active = TRUE AND (expires_at IS NULL OR expires_at > NOW())
ORDER BY created_at DESC LIMIT 1`, userID, premium)
	return scanLink(row)
}

func (s *Store) CreateLink(ctx context.Context, userID int64, code string, premium bool) (*Link, error) {
	row := s.pool.QueryRow(ctx, `INSERT INTO links (user_id, link_code, is_premium) VALUES ($1, $2, $3)
RETURNING `+linkColumns, userID, code, premium)
	return scanLink(row)
}

func (s *Store) LinkByCode(ctx context.Context, code string) (*Link, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+linkColumns+` FROM links
WHERE link_code = $1 AND is_active = TRUE AND (expires_at IS NULL OR expires_at > NOW())
LIMIT 1`, strings.TrimSpace(code))
	return scanLink(row)
}

func (s *Store) LinksOfUser(ctx context.Context, userID int64) ([]Link, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+linkColumns+` FROM links WHERE user_id = $1 ORDER BY created_at DESC LIMIT 20`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	links := make([]Link, 0, 20)
	for rows.Next() {
		var link Link
		if err := rows.Scan(&link.ID, &link.UserID, &link.LinkCode, &link.IsPremium, &link.ExpiresAt, &link.IsActive, &link.CreatedAt); err != nil {
			return nil, err
		}
		links = append(links, link)
	}
	return links, rows.Err()
}

func (s *Store) DeactivateLink(ctx context.Context, id, userID int64) error {
	_, err := s.pool.Exec(ctx, `UPDATE links SET is_active = FALSE WHERE id = $1 AND user_id = $2`, id, userID)
	return err
}

func (s *Store) ReplacePremiumLink(ctx context.Context, userID int64, code string) (*Link, error) {
	if _, err := s.pool.Exec(ctx, `UPDATE links SET is_active = FALSE WHERE user_id = $1 AND is_premium = TRUE AND is_active = TRUE`, userID); err != nil {
		return nil, err
	}
	return s.CreateLink(ctx, userID, code, true)
}

func scanAd(row pgx.Row) (*Ad, error) {
	var ad Ad
	err := row.Scan(&ad.ID, &ad.UserID, &ad.AdText, &ad.MediaID, &ad.MediaType, &ad.CreatedAt, &ad.ExpiresAt, &ad.Status)
	if err != nil {
		return nil, normalizeError(err)
	}
	return &ad, nil
}

const adColumns = `id, user_id, ad_text, media_id, media_type, created_at, expires_at, status`

func (s *Store) CreateAd(ctx context.Context, userID int64, text, mediaID, mediaType string) (*Ad, error) {
	row := s.pool.QueryRow(ctx, `INSERT INTO ads (user_id, ad_text, media_id, media_type) VALUES ($1, $2, $3, $4)
RETURNING `+adColumns, userID, text, mediaID, mediaType)
	return scanAd(row)
}

func (s *Store) Ad(ctx context.Context, id int64) (*Ad, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+adColumns+` FROM ads WHERE id = $1`, id)
	return scanAd(row)
}

func (s *Store) PendingAds(ctx context.Context) ([]Ad, error) {
	rows, err := s.pool.Query(ctx, `SELECT `+adColumns+` FROM ads WHERE status = 'pending' ORDER BY created_at ASC LIMIT 20`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ads := make([]Ad, 0, 20)
	for rows.Next() {
		var ad Ad
		if err := rows.Scan(&ad.ID, &ad.UserID, &ad.AdText, &ad.MediaID, &ad.MediaType, &ad.CreatedAt, &ad.ExpiresAt, &ad.Status); err != nil {
			return nil, err
		}
		ads = append(ads, ad)
	}
	return ads, rows.Err()
}

func (s *Store) ActiveAd(ctx context.Context) (*Ad, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+adColumns+` FROM ads
WHERE status = 'active' AND expires_at IS NOT NULL AND expires_at > NOW()
ORDER BY created_at DESC LIMIT 1`)
	return scanAd(row)
}

func (s *Store) PendingAdOfUser(ctx context.Context, userID int64) (*Ad, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+adColumns+` FROM ads
WHERE user_id = $1 AND status = 'pending' ORDER BY created_at DESC LIMIT 1`, userID)
	return scanAd(row)
}

func (s *Store) SetAdStatus(ctx context.Context, id int64, status string) error {
	_, err := s.pool.Exec(ctx, `UPDATE ads SET status = $2 WHERE id = $1`, id, status)
	return err
}

func (s *Store) ApproveAd(ctx context.Context, id int64, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `UPDATE ads SET status = 'active', expires_at = $2 WHERE id = $1`, id, expiresAt)
	return err
}

func (s *Store) ExpireAds(ctx context.Context) error {
	_, err := s.pool.Exec(ctx, `UPDATE ads SET status = 'expired' WHERE status = 'active' AND expires_at IS NOT NULL AND expires_at <= NOW()`)
	return err
}

func (s *Store) CreatePayment(ctx context.Context, userID, amount int64, kind string) (*Payment, error) {
	var record Payment
	err := s.pool.QueryRow(ctx, `INSERT INTO payments (user_id, amount, type) VALUES ($1, $2, $3)
RETURNING id, user_id, amount, type, status, invoice_token, created_at`, userID, amount, kind).
		Scan(&record.ID, &record.UserID, &record.Amount, &record.Type, &record.Status, &record.InvoiceToken, &record.CreatedAt)
	if err != nil {
		return nil, err
	}
	return &record, nil
}

func (s *Store) SetInvoiceToken(ctx context.Context, id int64, token string) error {
	_, err := s.pool.Exec(ctx, `UPDATE payments SET invoice_token = $2 WHERE id = $1`, id, token)
	return err
}

func scanPayment(row pgx.Row) (*Payment, error) {
	var record Payment
	err := row.Scan(&record.ID, &record.UserID, &record.Amount, &record.Type, &record.Status, &record.InvoiceToken, &record.CreatedAt)
	if err != nil {
		return nil, normalizeError(err)
	}
	return &record, nil
}

const paymentColumns = `id, user_id, amount, type, status, invoice_token, created_at`

func (s *Store) Payment(ctx context.Context, id int64) (*Payment, error) {
	row := s.pool.QueryRow(ctx, `SELECT `+paymentColumns+` FROM payments WHERE id = $1`, id)
	return scanPayment(row)
}

func (s *Store) PaymentByToken(ctx context.Context, token string) (*Payment, error) {
	if strings.TrimSpace(token) == "" {
		return nil, ErrNotFound
	}
	row := s.pool.QueryRow(ctx, `SELECT `+paymentColumns+` FROM payments WHERE invoice_token = $1 ORDER BY created_at DESC LIMIT 1`, token)
	return scanPayment(row)
}

func (s *Store) MarkPaid(ctx context.Context, id int64) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE payments SET status = 'paid' WHERE id = $1 AND status <> 'paid'`, id)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

func (s *Store) DeliveryExists(ctx context.Context, deliveryID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM deliveries WHERE delivery_id = $1)`, deliveryID).Scan(&exists)
	if err != nil {
		return false, err
	}
	return exists, nil
}

func (s *Store) AddDelivery(ctx context.Context, deliveryID string) error {
	_, err := s.pool.Exec(ctx, `INSERT INTO deliveries (delivery_id) VALUES ($1) ON CONFLICT (delivery_id) DO NOTHING`, deliveryID)
	return err
}
