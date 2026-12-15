package repository

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

type CommentRepository struct{ db *database.DB }

func NewCommentRepository(db *database.DB) *CommentRepository { return &CommentRepository{db: db} }

func scanComment(row interface{ Scan(...any) error }) (dto.DocumentComment, error) {
	var comment dto.DocumentComment
	var created time.Time
	err := row.Scan(&comment.ID, &comment.Author, &comment.Text, &created)
	comment.CreatedAt = created.UTC().Format(time.RFC3339Nano)
	return comment, err
}

func (r *CommentRepository) List(ctx context.Context, id uuid.UUID) ([]dto.DocumentComment, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT c.id,u.full_name,c.body,c.created_at
 FROM document_comments c JOIN users u ON u.id=c.author_id
 WHERE c.document_id=$1 ORDER BY c.created_at DESC,c.id DESC`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []dto.DocumentComment{}
	for rows.Next() {
		comment, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, comment)
	}
	return result, rows.Err()
}

func (r *CommentRepository) Add(ctx context.Context, id, author uuid.UUID, text string) (dto.DocumentComment, error) {
	return scanComment(r.db.QueryRowContext(ctx, `INSERT INTO document_comments(document_id,author_id,body)
 VALUES ($1,$2,$3) RETURNING id,(SELECT full_name FROM users WHERE id=$2),body,created_at`, id, author, text))
}
