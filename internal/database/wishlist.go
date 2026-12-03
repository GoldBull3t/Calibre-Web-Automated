package database

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

// WishlistItem representa um livro desejado para monitorização e auto-grab nas fontes.
type WishlistItem struct {
	ID              int64      `json:"id"`
	UserID          int64      `json:"user_id"`
	Title           string     `json:"title"`
	Author          string     `json:"author"`
	PreferredFormat string     `json:"preferred_format"`
	Status          string     `json:"status"` // "wanted", "grabbed", "paused"
	CreatedAt       time.Time  `json:"created_at"`
	GrabbedAt       *time.Time `json:"grabbed_at,omitempty"`
}

func (d *DB) EnsureWishlistTable(ctx context.Context) error {
	if d.appPool == nil {
		return errors.New("app.db não inicializado")
	}
	_, err := d.appPool.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS cwa_wishlist (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			title TEXT NOT NULL,
			author TEXT NOT NULL DEFAULT '',
			preferred_format TEXT NOT NULL DEFAULT 'EPUB',
			status TEXT NOT NULL DEFAULT 'wanted',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			grabbed_at DATETIME
		);
	`)
	return err
}

func (d *DB) AddWishlistItem(ctx context.Context, userID int64, title, author, preferredFormat string) (int64, error) {
	if d.appPool == nil {
		return 0, errors.New("app.db não inicializado")
	}
	_ = d.EnsureWishlistTable(ctx)
	if preferredFormat == "" {
		preferredFormat = "EPUB"
	}
	res, err := d.appPool.ExecContext(ctx, `
		INSERT INTO cwa_wishlist (user_id, title, author, preferred_format, status)
		VALUES (?, ?, ?, ?, 'wanted')
	`, userID, strings.TrimSpace(title), strings.TrimSpace(author), strings.ToUpper(strings.TrimSpace(preferredFormat)))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (d *DB) ListWishlistItems(ctx context.Context, userID int64) ([]WishlistItem, error) {
	if d.appPool == nil {
		return []WishlistItem{}, nil
	}
	_ = d.EnsureWishlistTable(ctx)

	query := `SELECT id, user_id, title, author, preferred_format, status, created_at, grabbed_at FROM cwa_wishlist`
	var args []any
	if userID > 0 {
		query += ` WHERE user_id = ?`
		args = append(args, userID)
	}
	query += ` ORDER BY created_at DESC`

	rows, err := d.appPool.QueryContext(ctx, query, args...)
	if err != nil {
		return []WishlistItem{}, err
	}
	defer rows.Close()

	list := make([]WishlistItem, 0)
	for rows.Next() {
		var it WishlistItem
		var grabbed sql.NullTime
		if err := rows.Scan(&it.ID, &it.UserID, &it.Title, &it.Author, &it.PreferredFormat, &it.Status, &it.CreatedAt, &grabbed); err != nil {
			continue
		}
		if grabbed.Valid {
			it.GrabbedAt = &grabbed.Time
		}
		list = append(list, it)
	}
	return list, rows.Err()
}

func (d *DB) DeleteWishlistItem(ctx context.Context, userID, itemID int64, isAdmin bool) error {
	if d.appPool == nil {
		return errors.New("app.db não inicializado")
	}
	_ = d.EnsureWishlistTable(ctx)
	if isAdmin {
		_, err := d.appPool.ExecContext(ctx, `DELETE FROM cwa_wishlist WHERE id = ?`, itemID)
		return err
	}
	_, err := d.appPool.ExecContext(ctx, `DELETE FROM cwa_wishlist WHERE id = ? AND user_id = ?`, itemID, userID)
	return err
}

func (d *DB) MarkWishlistGrabbed(ctx context.Context, itemID int64) error {
	if d.appPool == nil {
		return nil
	}
	_, err := d.appPool.ExecContext(ctx, `
		UPDATE cwa_wishlist SET status = 'grabbed', grabbed_at = CURRENT_TIMESTAMP WHERE id = ?
	`, itemID)
	return err
}

// HasBookTitle verifica rapidamente se já existe um livro com título semelhante na biblioteca.
func (d *DB) HasBookTitle(ctx context.Context, title string) bool {
	if d.roPool == nil {
		return false
	}
	t := strings.TrimSpace(title)
	if len(t) < 2 {
		return false
	}
	var count int
	err := d.roPool.QueryRowContext(ctx, `SELECT COUNT(*) FROM books WHERE LOWER(title) = LOWER(?) LIMIT 1`, t).Scan(&count)
	return err == nil && count > 0
}
