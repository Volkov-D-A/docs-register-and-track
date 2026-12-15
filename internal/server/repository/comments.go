package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

type CommentRepository struct{ db *database.DB }

func NewCommentRepository(db *database.DB) *CommentRepository { return &CommentRepository{db: db} }

// Even escaped JSON (six bytes per character) must fit the desktop's 1 MiB limit.
const commentPageSize = 30

func (r *CommentRepository) List(ctx context.Context, id uuid.UUID, cursor string) (dto.DocumentCommentPage, error) {
	page := dto.DocumentCommentPage{Items: []dto.DocumentComment{}}
	query := `SELECT c.id,u.full_name,c.body,c.created_at
 FROM document_comments c JOIN users u ON u.id=c.author_id WHERE c.document_id=$1`
	args := []any{id, commentPageSize + 1}
	if cursor != "" {
		pos, err := models.DecodeDocumentCursor(cursor)
		if err != nil {
			return page, err
		}
		query += ` AND (c.created_at,c.id)<($3,$4)`
		args = append(args, pos.CreatedAt, pos.ID)
	}
	rows, err := r.db.QueryContext(ctx, query+` ORDER BY c.created_at DESC,c.id DESC LIMIT $2`, args...)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	var lastID uuid.UUID
	var created time.Time
	for rows.Next() {
		if len(page.Items) == commentPageSize {
			page.NextCursor, err = models.EncodeDocumentCursor(created, lastID)
			return page, err
		}
		var item dto.DocumentComment
		if err := rows.Scan(&lastID, &item.Author, &item.Text, &created); err != nil {
			return page, err
		}
		item.ID = lastID.String()
		item.CreatedAt = created.UTC().Format(time.RFC3339Nano)
		page.Items = append(page.Items, item)
	}
	return page, rows.Err()
}

func (r *CommentRepository) Add(ctx context.Context, id, author uuid.UUID, text, key string) (dto.DocumentComment, error) {
	var item dto.DocumentComment
	var created time.Time
	err := r.db.QueryRowContext(ctx, `INSERT INTO document_comments(document_id,author_id,body,idempotency_key)
 VALUES ($1,$2,$3,$4) ON CONFLICT (document_id,author_id,idempotency_key) DO NOTHING
 RETURNING id,(SELECT full_name FROM users WHERE id=$2),body,created_at`, id, author, text, key).Scan(&item.ID, &item.Author, &item.Text, &created)
	if errors.Is(err, sql.ErrNoRows) {
		// A separate statement sees a concurrent insert after ON CONFLICT waited for it.
		err = r.db.QueryRowContext(ctx, `SELECT c.id,u.full_name,c.body,c.created_at FROM document_comments c
 JOIN users u ON u.id=c.author_id WHERE c.document_id=$1 AND c.author_id=$2 AND c.idempotency_key=$3`, id, author, key).Scan(&item.ID, &item.Author, &item.Text, &created)
		if err == nil && item.Text != text {
			return dto.DocumentComment{}, models.NewConflict("Ключ уже использован для другого комментария")
		}
	}
	item.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	return item, err
}
