package database

import (
	"context"
	"errors"
	"strings"
	"time"
)

// BookAnnotation representa um sublinhado ou nota pessoal num livro (EPUB CFI ou página PDF).
type BookAnnotation struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	BookID    int64     `json:"book_id"`
	Format    string    `json:"format"`
	Location  string    `json:"location"`
	Text      string    `json:"text"`
	Note      string    `json:"note"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at"`
}

// EnsureAnnotationsTable garante que a tabela book_annotations existe no app.db.
func (d *DB) EnsureAnnotationsTable(ctx context.Context) error {
	if d.appPool == nil {
		return errors.New("app.db não inicializado")
	}
	_, err := d.appPool.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS book_annotations (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			user_id INTEGER NOT NULL,
			book_id INTEGER NOT NULL,
			format TEXT NOT NULL DEFAULT 'epub',
			location TEXT NOT NULL,
			text TEXT NOT NULL DEFAULT '',
			note TEXT NOT NULL DEFAULT '',
			color TEXT NOT NULL DEFAULT 'yellow',
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP
		);
		CREATE INDEX IF NOT EXISTS idx_book_annotations_lookup
			ON book_annotations (user_id, book_id, format);
	`)
	return err
}

// ListBookAnnotations devolve os sublinhados e notas do utilizador para um livro/formato.
func (d *DB) ListBookAnnotations(ctx context.Context, userID, bookID int64, format string) ([]BookAnnotation, error) {
	if err := d.EnsureAnnotationsTable(ctx); err != nil {
		return nil, err
	}
	fmtLower := strings.ToLower(strings.TrimSpace(format))
	query := `
		SELECT id, user_id, book_id, format, location, text, note, color, created_at
		FROM book_annotations
		WHERE user_id = ? AND book_id = ?
	`
	args := []any{userID, bookID}
	if fmtLower != "" {
		query += ` AND LOWER(format) = ?`
		args = append(args, fmtLower)
	}
	query += ` ORDER BY created_at DESC, id DESC`

	rows, err := d.appPool.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]BookAnnotation, 0)
	for rows.Next() {
		var a BookAnnotation
		if err := rows.Scan(&a.ID, &a.UserID, &a.BookID, &a.Format, &a.Location, &a.Text, &a.Note, &a.Color, &a.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// AddBookAnnotation grava um novo sublinhado ou nota pessoal.
func (d *DB) AddBookAnnotation(ctx context.Context, a BookAnnotation) (BookAnnotation, error) {
	if err := d.EnsureAnnotationsTable(ctx); err != nil {
		return a, err
	}
	if strings.TrimSpace(a.Location) == "" {
		return a, errors.New("localização da anotação é obrigatória")
	}
	fmtLower := strings.ToLower(strings.TrimSpace(a.Format))
	if fmtLower == "" {
		fmtLower = "epub"
	}
	color := strings.ToLower(strings.TrimSpace(a.Color))
	switch color {
	case "yellow", "green", "blue", "pink":
	default:
		color = "yellow"
	}

	res, err := d.appPool.ExecContext(ctx, `
		INSERT INTO book_annotations (user_id, book_id, format, location, text, note, color)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, a.UserID, a.BookID, fmtLower, a.Location, strings.TrimSpace(a.Text), strings.TrimSpace(a.Note), color)
	if err != nil {
		return a, err
	}
	id, _ := res.LastInsertId()
	a.ID = id
	a.Format = fmtLower
	a.Color = color
	a.CreatedAt = time.Now().UTC()
	return a, nil
}

// DeleteBookAnnotation remove uma anotação pertencente ao utilizador.
func (d *DB) DeleteBookAnnotation(ctx context.Context, userID, bookID, annID int64) error {
	if err := d.EnsureAnnotationsTable(ctx); err != nil {
		return err
	}
	_, err := d.appPool.ExecContext(ctx, `
		DELETE FROM book_annotations WHERE id = ? AND user_id = ? AND book_id = ?
	`, annID, userID, bookID)
	return err
}

// UpdateBookAnnotation atualiza o texto da nota e/ou cor de uma anotação do utilizador.
func (d *DB) UpdateBookAnnotation(ctx context.Context, userID, bookID, annID int64, note, color string) error {
	if err := d.EnsureAnnotationsTable(ctx); err != nil {
		return err
	}
	c := strings.ToLower(strings.TrimSpace(color))
	switch c {
	case "yellow", "green", "blue", "pink":
	case "":
		_, err := d.appPool.ExecContext(ctx, `
			UPDATE book_annotations SET note = ? WHERE id = ? AND user_id = ? AND book_id = ?
		`, strings.TrimSpace(note), annID, userID, bookID)
		return err
	default:
		c = "yellow"
	}
	_, err := d.appPool.ExecContext(ctx, `
		UPDATE book_annotations SET note = ?, color = ? WHERE id = ? AND user_id = ? AND book_id = ?
	`, strings.TrimSpace(note), c, annID, userID, bookID)
	return err
}
