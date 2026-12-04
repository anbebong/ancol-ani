package main

import (
	"database/sql"
	"errors"
	"time"

	"github.com/jmoiron/sqlx"
	_ "modernc.org/sqlite"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("already exists")
	ErrQuota     = errors.New("gif quota exceeded")
)

const defaultGifQuota = 3
const defaultWasmQuota = 3

type User struct {
	ID           int64  `db:"id"`
	Username     string `db:"username"`
	PasswordHash string `db:"password_hash"`
	IsAdmin      bool   `db:"is_admin"`
	GifQuota     int64  `db:"gif_quota"`
	WasmQuota    int64  `db:"wasm_quota"`
}

type UserSummary struct {
	ID        int64  `db:"id" json:"id"`
	Username  string `db:"username" json:"username"`
	CreatedAt string `db:"created_at" json:"createdAt"`
	IsAdmin   bool   `db:"is_admin" json:"isAdmin"`
	GifQuota  int64  `db:"gif_quota" json:"gifQuota"`
	GifCount  int64  `db:"gif_count" json:"gifCount"`
	HasPublic bool   `db:"has_public" json:"hasPublic"`
	WasmQuota int64  `db:"wasm_quota" json:"wasmQuota"`
	WasmCount int64  `db:"wasm_count" json:"wasmCount"`
}

// GifMeta is one GIF slot without its blob - used everywhere except the
// raw image-serving endpoints.
type GifMeta struct {
	ID        int64  `db:"id" json:"id"`
	IsPublic  bool   `db:"is_public" json:"isPublic"`
	Slug      string `db:"slug" json:"slug"`
	Name      string `db:"name" json:"name"`
	Tags      string `db:"tags" json:"tags"`
	CreatedAt string `db:"created_at" json:"createdAt"`
	UpdatedAt string `db:"updated_at" json:"updatedAt"`
	Stars     int64  `db:"stars" json:"stars"` // stars received (kept while unshared)
}

type PublicEntry struct {
	Slug      string `db:"slug" json:"slug"`
	Username  string `db:"username" json:"username"`
	Name      string `db:"name" json:"name"`
	Tags      string `db:"tags" json:"tags"`
	UpdatedAt string `db:"updated_at" json:"updatedAt"`
	Stars     int64  `db:"stars" json:"stars"`
	Starred   bool   `db:"starred" json:"starred"` // by the user asking
}

// WasmAdapterMeta is one wasm adapter slot's metadata (no file bytes - those
// stay on disk, this is just the DB row).
type WasmAdapterMeta struct {
	ID          int64  `db:"id" json:"id"`
	IsPublic    bool   `db:"is_public" json:"isPublic"`
	Slug        string `db:"slug" json:"slug"`
	Name        string `db:"name" json:"name"`
	Description string `db:"description" json:"description"`
	Author      string `db:"author" json:"author"`
	Version     string `db:"version" json:"version"`
	Tags        string `db:"tags" json:"tags"`
	SizeBytes   int64  `db:"size_bytes" json:"sizeBytes"`
	CreatedAt   string `db:"created_at" json:"createdAt"`
	UpdatedAt   string `db:"updated_at" json:"updatedAt"`
	Stars       int64  `db:"stars" json:"stars"`
}

type PublicWasmEntry struct {
	Slug        string `db:"slug" json:"slug"`
	Username    string `db:"username" json:"username"`
	Name        string `db:"name" json:"name"`
	Description string `db:"description" json:"description"`
	Author      string `db:"author" json:"author"`
	Version     string `db:"version" json:"version"`
	Tags        string `db:"tags" json:"tags"`
	UpdatedAt   string `db:"updated_at" json:"updatedAt"`
	Stars       int64  `db:"stars" json:"stars"`
	Starred     bool   `db:"starred" json:"starred"`
}

// Store wraps the DB connection. All queries use sqlx named-query syntax
// so switching driver (sqlite -> postgres, ...) is a matter of changing
// the connection string/driver name in config, not rewriting queries.
type Store struct {
	db     *sqlx.DB
	driver string
}

func OpenStore(driver, dsn string) (*Store, error) {
	db, err := sqlx.Connect(driver, dsn)
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, driver: driver}
	if err := s.migrate(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) CreateUser(username, passwordHash string) (int64, error) {
	res, err := s.db.NamedExec(
		`INSERT INTO users (username, password_hash, gif_quota, wasm_quota) VALUES (:username, :password_hash, :quota, :wasm_quota)`,
		map[string]any{"username": username, "password_hash": passwordHash, "quota": defaultGifQuota, "wasm_quota": defaultWasmQuota},
	)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, ErrDuplicate
		}
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) GetUserByUsername(username string) (*User, error) {
	var u User
	err := s.db.Get(&u, s.db.Rebind(`SELECT id, username, password_hash, is_admin, gif_quota, wasm_quota FROM users WHERE username = ?`), username)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *Store) GetUserByID(id int64) (*User, error) {
	var u User
	err := s.db.Get(&u, s.db.Rebind(`SELECT id, username, password_hash, is_admin, gif_quota, wasm_quota FROM users WHERE id = ?`), id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return &u, err
}

func (s *Store) ListUsers() ([]UserSummary, error) {
	users := []UserSummary{}
	err := s.db.Select(&users, `
		SELECT u.id, u.username, u.created_at, u.is_admin, u.gif_quota, u.wasm_quota,
		       (SELECT COUNT(*) FROM gifs g WHERE g.user_id = u.id) AS gif_count,
		       (SELECT COUNT(*) FROM wasm_adapters w WHERE w.user_id = u.id) AS wasm_count,
		       EXISTS(SELECT 1 FROM gifs g WHERE g.user_id = u.id AND g.is_public = 1) AS has_public
		FROM users u
		ORDER BY u.created_at DESC
	`)
	return users, err
}

// DeleteUser removes a user and all data owned by or referencing them,
// including wasm adapter files on disk - collected here (before the rows
// naming them are deleted) and removed by the caller after a successful
// commit, mirroring DeleteWasmAdapter's path-then-commit-then-file-delete
// order. GIFs need no such step: their bytes live in the DB, not on disk.
func (s *Store) DeleteUser(id int64) ([]string, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var wasmPaths []string
	if err := tx.Select(&wasmPaths, tx.Rebind(`SELECT path FROM wasm_adapters WHERE user_id = ?`), id); err != nil {
		return nil, err
	}

	if _, err := tx.Exec(tx.Rebind(`DELETE FROM share_history WHERE user_id = ?`), id); err != nil {
		return nil, err
	}
	// stars this user gave, and stars on this user's GIFs
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM gif_stars WHERE user_id = ? OR gif_id IN (SELECT id FROM gifs WHERE user_id = ?)`), id, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM gifs WHERE user_id = ?`), id); err != nil {
		return nil, err
	}
	// stars this user gave, and stars on this user's wasm adapters
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM wasm_stars WHERE user_id = ? OR adapter_id IN (SELECT id FROM wasm_adapters WHERE user_id = ?)`), id, id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM wasm_share_history WHERE adapter_id IN (SELECT id FROM wasm_adapters WHERE user_id = ?)`), id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM wasm_adapters WHERE user_id = ?`), id); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM sessions WHERE user_id = ?`), id); err != nil {
		return nil, err
	}
	res, err := tx.Exec(tx.Rebind(`DELETE FROM users WHERE id = ?`), id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, ErrNotFound
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return wasmPaths, nil
}

func (s *Store) SetAdmin(username string, isAdmin bool) error {
	res, err := s.db.Exec(s.db.Rebind(`UPDATE users SET is_admin = ? WHERE username = ?`), isAdmin, username)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetGifQuota is an admin-only action: the per-user GIF slot limit is
// itself a piece of user information admins can view/edit.
func (s *Store) SetGifQuota(userID int64, quota int64) error {
	res, err := s.db.Exec(s.db.Rebind(`UPDATE users SET gif_quota = ? WHERE id = ?`), quota, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminUnpublish removes public sharing from whichever gif owns slug -
// unlike UnshareGif (which also checks ownership), this lets an admin
// take down any user's public GIF.
func (s *Store) AdminUnpublish(slug string) error {
	res, err := s.db.Exec(s.db.Rebind(`UPDATE gifs SET is_public = 0, slug = NULL WHERE slug = ?`), slug)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetWasmQuota is an admin-only action: the per-user wasm adapter slot
// limit is itself a piece of user information admins can view/edit.
func (s *Store) SetWasmQuota(userID int64, quota int64) error {
	res, err := s.db.Exec(s.db.Rebind(`UPDATE users SET wasm_quota = ? WHERE id = ?`), quota, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// AdminUnpublishWasm removes public sharing from whichever wasm adapter
// owns slug - unlike UnshareWasmAdapter (which also checks ownership), this
// lets an admin take down any user's public adapter.
func (s *Store) AdminUnpublishWasm(slug string) error {
	res, err := s.db.Exec(s.db.Rebind(`UPDATE wasm_adapters SET is_public = 0, slug = NULL WHERE slug = ?`), slug)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) CreateSession(jti string, userID int64, expiresAt time.Time) error {
	_, err := s.db.NamedExec(
		`INSERT INTO sessions (jti, user_id, expires_at) VALUES (:jti, :user_id, :expires_at)`,
		map[string]any{"jti": jti, "user_id": userID, "expires_at": expiresAt.UTC().Format(time.RFC3339)},
	)
	return err
}

// IsSessionValid returns the user id for a non-revoked, non-expired
// session, or ErrNotFound otherwise.
func (s *Store) IsSessionValid(jti string) (int64, error) {
	var row struct {
		UserID    int64   `db:"user_id"`
		ExpiresAt string  `db:"expires_at"`
		RevokedAt *string `db:"revoked_at"`
	}
	err := s.db.Get(&row, s.db.Rebind(`SELECT user_id, expires_at, revoked_at FROM sessions WHERE jti = ?`), jti)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	if row.RevokedAt != nil {
		return 0, ErrNotFound
	}
	expiresAt, err := time.Parse(time.RFC3339, row.ExpiresAt)
	if err != nil || time.Now().UTC().After(expiresAt) {
		return 0, ErrNotFound
	}
	return row.UserID, nil
}

// SessionExpiry returns when a still-valid session expires.
func (s *Store) SessionExpiry(jti string) (time.Time, error) {
	var raw string
	err := s.db.Get(&raw, s.db.Rebind(`SELECT expires_at FROM sessions WHERE jti = ? AND revoked_at IS NULL`), jti)
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ErrNotFound
	}
	if err != nil {
		return time.Time{}, err
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || time.Now().UTC().After(t) {
		return time.Time{}, ErrNotFound
	}
	return t, nil
}

func (s *Store) RevokeSession(jti string) error {
	_, err := s.db.Exec(s.db.Rebind(`UPDATE sessions SET revoked_at = ? WHERE jti = ?`),
		time.Now().UTC().Format(time.RFC3339), jti)
	return err
}

// RevokeOtherSessions revokes every still-active session of userID except
// keepJTI (the one making the request), e.g. after a password change so a
// leaked old password/token can't keep a foothold on other devices.
func (s *Store) RevokeOtherSessions(userID int64, keepJTI string) error {
	_, err := s.db.Exec(s.db.Rebind(`UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND jti <> ? AND revoked_at IS NULL`),
		time.Now().UTC().Format(time.RFC3339), userID, keepJTI)
	return err
}

func (s *Store) RevokeAllSessions(userID int64) error {
	_, err := s.db.Exec(s.db.Rebind(`UPDATE sessions SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`),
		time.Now().UTC().Format(time.RFC3339), userID)
	return err
}

func (s *Store) SetPasswordHash(userID int64, passwordHash string) error {
	res, err := s.db.Exec(s.db.Rebind(`UPDATE users SET password_hash = ? WHERE id = ?`), passwordHash, userID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// CreateGif adds a new GIF slot for userID, enforcing the user's quota.
// Returns the new gif's id.
func (s *Store) CreateGif(userID int64, data []byte) (int64, error) {
	user, err := s.GetUserByID(userID)
	if err != nil {
		return 0, err
	}

	var count int64
	if err := s.db.Get(&count, s.db.Rebind(`SELECT COUNT(*) FROM gifs WHERE user_id = ?`), userID); err != nil {
		return 0, err
	}
	if count >= user.GifQuota {
		return 0, ErrQuota
	}

	res, err := s.db.NamedExec(`
		INSERT INTO gifs (user_id, data) VALUES (:user_id, :data)
	`, map[string]any{"user_id": userID, "data": data})
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListGifs returns one page of a user's gif library (newest last, same
// order as before pagination existed) plus the total count so the UI
// can render a page X/Y indicator.
func (s *Store) ListGifs(userID int64, limit, offset int) ([]GifMeta, int64, error) {
	gifs := []GifMeta{}
	err := s.db.Select(&gifs, s.db.Rebind(`
		SELECT id, is_public, COALESCE(slug, '') AS slug,
		       COALESCE(name, '') AS name, COALESCE(tags, '') AS tags,
		       created_at, updated_at,
		       (SELECT COUNT(*) FROM gif_stars st WHERE st.gif_id = gifs.id) AS stars
		FROM gifs WHERE user_id = ? ORDER BY created_at ASC
		LIMIT ? OFFSET ?
	`), userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	var total int64
	err = s.db.Get(&total, s.db.Rebind(`SELECT COUNT(*) FROM gifs WHERE user_id = ?`), userID)
	return gifs, total, err
}

// DeleteGif removes a gif slot the caller owns.
func (s *Store) DeleteGif(userID, gifID int64) error {
	tx, err := s.db.Beginx()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if _, err := tx.Exec(tx.Rebind(`DELETE FROM share_history WHERE gif_id = ?`), gifID); err != nil {
		return err
	}
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM gif_stars WHERE gif_id IN (SELECT id FROM gifs WHERE id = ? AND user_id = ?)`), gifID, userID); err != nil {
		return err
	}
	res, err := tx.Exec(tx.Rebind(`DELETE FROM gifs WHERE id = ? AND user_id = ?`), gifID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}

	return tx.Commit()
}

// GetGifData returns one gif's blob, scoped to its owner - this is what
// "sync" means: the client picks one slot from the user's library and
// pulls it explicitly, there's no server-side "current" gif anymore.
func (s *Store) GetGifData(userID, gifID int64) ([]byte, error) {
	var data []byte
	err := s.db.Get(&data, s.db.Rebind(`SELECT data FROM gifs WHERE id = ? AND user_id = ?`), gifID, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return data, err
}

// ShareGif publishes one gif slot under a random slug, with a required
// display name and optional comma-separated tags so other users can find
// it (by name/tag text search, or by browsing a given publisher).
// Ownership is enforced by the user_id match in the WHERE clause.
func (s *Store) ShareGif(userID, gifID int64, slug, name, tags string) error {
	res, err := s.db.Exec(s.db.Rebind(`
		UPDATE gifs SET is_public = 1, slug = ?, name = ?, tags = ?, updated_at = `+now(s.driver)+`
		WHERE id = ? AND user_id = ?
	`), slug, name, tags, gifID, userID)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicate
		}
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return s.logShare(userID, gifID, slug)
}

func (s *Store) UnshareGif(userID, gifID int64) error {
	res, err := s.db.Exec(s.db.Rebind(`
		UPDATE gifs SET is_public = 0, slug = NULL, updated_at = `+now(s.driver)+`
		WHERE id = ? AND user_id = ?
	`), gifID, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return s.logUnshare(gifID)
}

func (s *Store) logShare(userID, gifID int64, slug string) error {
	_, err := s.db.NamedExec(
		`INSERT INTO share_history (user_id, gif_id, slug) VALUES (:user_id, :gif_id, :slug)`,
		map[string]any{"user_id": userID, "gif_id": gifID, "slug": slug},
	)
	return err
}

// logUnshare closes out the most recent still-active share period for
// this specific gif slot.
func (s *Store) logUnshare(gifID int64) error {
	_, err := s.db.NamedExec(`
		UPDATE share_history SET unshared_at = `+now(s.driver)+`
		WHERE id = (
			SELECT id FROM share_history
			WHERE gif_id = :gif_id AND unshared_at IS NULL
			ORDER BY id DESC LIMIT 1
		)
	`, map[string]any{"gif_id": gifID})
	return err
}

// SetStar stars (on=true) or unstars a public GIF for userID and returns
// the GIF's star count and whether userID now stars it. Starring twice or
// unstarring something not starred is a no-op. ErrNotFound when no public
// GIF has that slug.
func (s *Store) SetStar(userID int64, slug string, on bool) (stars int64, starred bool, err error) {
	var gifID int64
	err = s.db.Get(&gifID, s.db.Rebind(`SELECT id FROM gifs WHERE slug = ? AND is_public = 1`), slug)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, ErrNotFound
	}
	if err != nil {
		return 0, false, err
	}

	if on {
		_, err = s.db.Exec(s.db.Rebind(`INSERT INTO gif_stars (user_id, gif_id) VALUES (?, ?) ON CONFLICT DO NOTHING`), userID, gifID)
	} else {
		_, err = s.db.Exec(s.db.Rebind(`DELETE FROM gif_stars WHERE user_id = ? AND gif_id = ?`), userID, gifID)
	}
	if err != nil {
		return 0, false, err
	}
	if err = s.db.Get(&stars, s.db.Rebind(`SELECT COUNT(*) FROM gif_stars WHERE gif_id = ?`), gifID); err != nil {
		return 0, false, err
	}
	return stars, on, nil
}

func (s *Store) GetPublicBySlug(slug string) ([]byte, error) {
	var data []byte
	err := s.db.Get(&data, s.db.Rebind(`SELECT data FROM gifs WHERE slug = ? AND is_public = 1`), slug)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return data, err
}

// ListPublic lists one page of public gifs, newest first, optionally
// filtered by a free-text search over name+tags (q) and/or an exact
// publisher username (user). Both filters are optional and combine with
// AND. Returns the page plus the total count matching the same filters
// (for a page X/Y indicator).
// ListPublic lists public GIFs with their star count and whether viewerID
// starred each one. sort "stars" puts the most-starred first (newest
// first among ties); anything else is newest first.
func (s *Store) ListPublic(viewerID int64, limit, offset int, q, user, sort string) ([]PublicEntry, int64, error) {
	where := `WHERE g.is_public = 1`
	args := []any{}
	if q != "" {
		where += ` AND (g.name LIKE ? OR g.tags LIKE ?)`
		like := "%" + q + "%"
		args = append(args, like, like)
	}
	if user != "" {
		where += ` AND u.username = ?`
		args = append(args, user)
	}

	order := `g.updated_at DESC`
	if sort == "stars" {
		order = `stars DESC, g.updated_at DESC`
	}

	entries := []PublicEntry{}
	listQuery := `
		SELECT g.slug, u.username, COALESCE(g.name, '') AS name, COALESCE(g.tags, '') AS tags, g.updated_at,
		       (SELECT COUNT(*) FROM gif_stars st WHERE st.gif_id = g.id) AS stars,
		       EXISTS (SELECT 1 FROM gif_stars st WHERE st.gif_id = g.id AND st.user_id = ?) AS starred
		FROM gifs g JOIN users u ON u.id = g.user_id
		` + where + `
		ORDER BY ` + order + ` LIMIT ? OFFSET ?
	`
	// viewerID's placeholder comes first (it's in the SELECT list)
	listArgs := append(append([]any{viewerID}, args...), limit, offset)
	if err := s.db.Select(&entries, s.db.Rebind(listQuery), listArgs...); err != nil {
		return nil, 0, err
	}

	var total int64
	countQuery := `SELECT COUNT(*) FROM gifs g JOIN users u ON u.id = g.user_id ` + where
	err := s.db.Get(&total, s.db.Rebind(countQuery), args...)
	return entries, total, err
}

// CreateWasmAdapter adds a new wasm adapter slot for userID, enforcing the
// user's quota. name/description/author/version are read out of info (
// already validated by the caller) and stored as a snapshot at upload time -
// they are never updated on re-list. Returns the new adapter's id.
func (s *Store) CreateWasmAdapter(userID int64, path string, sizeBytes int64, info map[string]any) (int64, error) {
	user, err := s.GetUserByID(userID)
	if err != nil {
		return 0, err
	}

	var count int64
	if err := s.db.Get(&count, s.db.Rebind(`SELECT COUNT(*) FROM wasm_adapters WHERE user_id = ?`), userID); err != nil {
		return 0, err
	}
	if count >= user.WasmQuota {
		return 0, ErrQuota
	}

	res, err := s.db.NamedExec(`
		INSERT INTO wasm_adapters (user_id, path, size_bytes, name, description, author, version)
		VALUES (:user_id, :path, :size_bytes, :name, :description, :author, :version)
	`, map[string]any{
		"user_id":     userID,
		"path":        path,
		"size_bytes":  sizeBytes,
		"name":        info["name"],
		"description": info["description"],
		"author":      info["author"],
		"version":     info["version"],
	})
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// ListWasmAdapters returns one page of a user's wasm adapter library
// (newest last) plus the total count so the UI can render a page X/Y
// indicator.
func (s *Store) ListWasmAdapters(userID int64, limit, offset int) ([]WasmAdapterMeta, int64, error) {
	adapters := []WasmAdapterMeta{}
	err := s.db.Select(&adapters, s.db.Rebind(`
		SELECT id, is_public, COALESCE(slug, '') AS slug,
		       COALESCE(name, '') AS name, COALESCE(description, '') AS description,
		       COALESCE(author, '') AS author, COALESCE(version, '') AS version,
		       COALESCE(tags, '') AS tags, size_bytes,
		       created_at, updated_at,
		       (SELECT COUNT(*) FROM wasm_stars st WHERE st.adapter_id = wasm_adapters.id) AS stars
		FROM wasm_adapters WHERE user_id = ? ORDER BY created_at ASC
		LIMIT ? OFFSET ?
	`), userID, limit, offset)
	if err != nil {
		return nil, 0, err
	}

	var total int64
	err = s.db.Get(&total, s.db.Rebind(`SELECT COUNT(*) FROM wasm_adapters WHERE user_id = ?`), userID)
	return adapters, total, err
}

// GetWasmAdapterPath returns one adapter's file path, scoped to its owner.
func (s *Store) GetWasmAdapterPath(userID, id int64) (string, error) {
	var path string
	err := s.db.Get(&path, s.db.Rebind(`SELECT path FROM wasm_adapters WHERE id = ? AND user_id = ?`), id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return path, err
}

// DeleteWasmAdapter removes an adapter slot the caller owns, returning its
// file path so the caller can delete the file after the transaction
// commits (never before).
func (s *Store) DeleteWasmAdapter(userID, id int64) (string, error) {
	tx, err := s.db.Beginx()
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var path string
	err = tx.Get(&path, tx.Rebind(`SELECT path FROM wasm_adapters WHERE id = ? AND user_id = ?`), id, userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}

	if _, err := tx.Exec(tx.Rebind(`DELETE FROM wasm_share_history WHERE adapter_id = ?`), id); err != nil {
		return "", err
	}
	if _, err := tx.Exec(tx.Rebind(`DELETE FROM wasm_stars WHERE adapter_id IN (SELECT id FROM wasm_adapters WHERE id = ? AND user_id = ?)`), id, userID); err != nil {
		return "", err
	}
	res, err := tx.Exec(tx.Rebind(`DELETE FROM wasm_adapters WHERE id = ? AND user_id = ?`), id, userID)
	if err != nil {
		return "", err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return "", ErrNotFound
	}

	return path, tx.Commit()
}

// ShareWasmAdapter publishes one adapter slot under a random slug.
// name/description/author/version come from upload-time info(), not from
// the share call - only tags are settable here, same as GIFs, since info()
// has no concept of tags. Ownership is enforced by the user_id match in
// the WHERE clause.
func (s *Store) ShareWasmAdapter(userID, id int64, slug, tags string) error {
	res, err := s.db.Exec(s.db.Rebind(`
		UPDATE wasm_adapters SET is_public = 1, slug = ?, tags = ?, updated_at = `+now(s.driver)+`
		WHERE id = ? AND user_id = ?
	`), slug, tags, id, userID)
	if err != nil {
		if isUniqueViolation(err) {
			return ErrDuplicate
		}
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return s.logWasmShare(userID, id, slug)
}

func (s *Store) UnshareWasmAdapter(userID, id int64) error {
	res, err := s.db.Exec(s.db.Rebind(`
		UPDATE wasm_adapters SET is_public = 0, slug = NULL, updated_at = `+now(s.driver)+`
		WHERE id = ? AND user_id = ?
	`), id, userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNotFound
	}
	return s.logWasmUnshare(id)
}

func (s *Store) logWasmShare(userID, id int64, slug string) error {
	_, err := s.db.NamedExec(
		`INSERT INTO wasm_share_history (user_id, adapter_id, slug) VALUES (:user_id, :adapter_id, :slug)`,
		map[string]any{"user_id": userID, "adapter_id": id, "slug": slug},
	)
	return err
}

// logWasmUnshare closes out the most recent still-active share period for
// this specific adapter slot.
func (s *Store) logWasmUnshare(id int64) error {
	_, err := s.db.NamedExec(`
		UPDATE wasm_share_history SET unshared_at = `+now(s.driver)+`
		WHERE id = (
			SELECT id FROM wasm_share_history
			WHERE adapter_id = :adapter_id AND unshared_at IS NULL
			ORDER BY id DESC LIMIT 1
		)
	`, map[string]any{"adapter_id": id})
	return err
}

// SetWasmStar stars (on=true) or unstars a public wasm adapter for userID
// and returns the adapter's star count and whether userID now stars it.
// Starring twice or unstarring something not starred is a no-op.
// ErrNotFound when no public adapter has that slug.
func (s *Store) SetWasmStar(userID int64, slug string, on bool) (stars int64, starred bool, err error) {
	var id int64
	err = s.db.Get(&id, s.db.Rebind(`SELECT id FROM wasm_adapters WHERE slug = ? AND is_public = 1`), slug)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, ErrNotFound
	}
	if err != nil {
		return 0, false, err
	}

	if on {
		_, err = s.db.Exec(s.db.Rebind(`INSERT INTO wasm_stars (user_id, adapter_id) VALUES (?, ?) ON CONFLICT DO NOTHING`), userID, id)
	} else {
		_, err = s.db.Exec(s.db.Rebind(`DELETE FROM wasm_stars WHERE user_id = ? AND adapter_id = ?`), userID, id)
	}
	if err != nil {
		return 0, false, err
	}
	if err = s.db.Get(&stars, s.db.Rebind(`SELECT COUNT(*) FROM wasm_stars WHERE adapter_id = ?`), id); err != nil {
		return 0, false, err
	}
	return stars, on, nil
}

// GetPublicWasmPath returns a public adapter's file path by slug.
func (s *Store) GetPublicWasmPath(slug string) (string, error) {
	var path string
	err := s.db.Get(&path, s.db.Rebind(`SELECT path FROM wasm_adapters WHERE slug = ? AND is_public = 1`), slug)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return path, err
}

// ListPublicWasm lists one page of public wasm adapters, newest first,
// optionally filtered by a free-text search over name/description/tags
// (q). Returns the page plus the total count matching the same filter (for
// a page X/Y indicator).
func (s *Store) ListPublicWasm(viewerID int64, limit, offset int, q, sort string) ([]PublicWasmEntry, int64, error) {
	where := `WHERE a.is_public = 1`
	args := []any{}
	if q != "" {
		where += ` AND (a.name LIKE ? OR a.description LIKE ? OR a.tags LIKE ?)`
		like := "%" + q + "%"
		args = append(args, like, like, like)
	}

	order := `a.updated_at DESC`
	if sort == "stars" {
		order = `stars DESC, a.updated_at DESC`
	}

	entries := []PublicWasmEntry{}
	listQuery := `
		SELECT a.slug, u.username, COALESCE(a.name, '') AS name, COALESCE(a.description, '') AS description,
		       COALESCE(a.author, '') AS author, COALESCE(a.version, '') AS version,
		       COALESCE(a.tags, '') AS tags, a.updated_at,
		       (SELECT COUNT(*) FROM wasm_stars st WHERE st.adapter_id = a.id) AS stars,
		       EXISTS (SELECT 1 FROM wasm_stars st WHERE st.adapter_id = a.id AND st.user_id = ?) AS starred
		FROM wasm_adapters a JOIN users u ON u.id = a.user_id
		` + where + `
		ORDER BY ` + order + ` LIMIT ? OFFSET ?
	`
	// viewerID's placeholder comes first (it's in the SELECT list)
	listArgs := append(append([]any{viewerID}, args...), limit, offset)
	if err := s.db.Select(&entries, s.db.Rebind(listQuery), listArgs...); err != nil {
		return nil, 0, err
	}

	var total int64
	countQuery := `SELECT COUNT(*) FROM wasm_adapters a JOIN users u ON u.id = a.user_id ` + where
	err := s.db.Get(&total, s.db.Rebind(countQuery), args...)
	return entries, total, err
}

func now(driver string) string {
	if driver == "sqlite" {
		return "datetime('now')"
	}
	return "now()"
}

func isUniqueViolation(err error) bool {
	// Covers SQLite's error text; a Postgres driver would need its own
	// check (pq/pgx expose a structured error code instead of a string).
	if err == nil {
		return false
	}
	msg := err.Error()
	return contains(msg, "UNIQUE constraint failed") || contains(msg, "unique constraint")
}

func contains(s, substr string) bool {
	for i := 0; i+len(substr) <= len(s); i++ {
		if s[i:i+len(substr)] == substr {
			return true
		}
	}
	return false
}
