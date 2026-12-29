package repository

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

// LinkRepository предоставляет методы для работы со связями между документами в БД.
type LinkRepository struct {
	db     *database.DB
	outbox *OutboxRepository
}

func (r *LinkRepository) SetOutbox(outbox *OutboxRepository) { r.outbox = outbox }

type linkSQLExecutor interface {
	ExecContext(ctx context.Context, query string, args ...interface{}) (sql.Result, error)
}

// NewLinkRepository создает новый экземпляр LinkRepository.
func NewLinkRepository(db *database.DB) *LinkRepository {
	return &LinkRepository{db: db}
}

func (r *LinkRepository) CreateWithOutbox(ctx context.Context, link *models.DocumentLink, effects []models.OutboxEvent) error {
	if r.outbox == nil {
		return ErrOutboxNotConfigured
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertDocumentLink(ctx, tx, link); err != nil {
		return err
	}
	for _, effect := range effects {
		if err := r.outbox.EnqueueTx(tx, effect); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *LinkRepository) CreateAndCancelOrderWithOutbox(ctx context.Context, link *models.DocumentLink, effects []models.OutboxEvent) error {
	if r.outbox == nil {
		return ErrOutboxNotConfigured
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := insertDocumentLink(ctx, tx, link); err != nil {
		return err
	}
	if err := cancelAdministrativeOrderByLink(ctx, tx, link.TargetID, link.CreatedAt); err != nil {
		return err
	}
	for _, effect := range effects {
		if err := r.outbox.EnqueueTx(tx, effect); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func insertDocumentLink(ctx context.Context, tx *sql.Tx, link *models.DocumentLink) error {
	err := tx.QueryRowContext(ctx, `INSERT INTO document_links (id, source_document_id, target_document_id, link_type)
		VALUES ($1, $2, $3, $4) RETURNING created_at`, link.ID, link.SourceID, link.TargetID, link.LinkType).Scan(&link.CreatedAt)
	if isUniqueViolation(err, "document_links_source_document_id_target_document_id_key") {
		return models.NewConflictWrapped("связь между этими документами уже существует", err)
	}
	return err
}

func cancelAdministrativeOrderByLink(ctx context.Context, executor linkSQLExecutor, id uuid.UUID, cancelledAt time.Time) error {
	if _, err := executor.ExecContext(ctx, `
		UPDATE documents d SET updated_at = CURRENT_TIMESTAMP, edit_version = d.edit_version + 1
		FROM administrative_order_details ord
		WHERE ord.document_id = d.id AND d.id = $1 AND d.kind = $2
		  AND (ord.is_active = true OR ord.cancelled_at IS DISTINCT FROM $3)
	`, id, models.DocumentKindAdministrativeOrder, cancelledAt); err != nil {
		return fmt.Errorf("failed to update administrative order root cancellation timestamp: %w", err)
	}
	if _, err := executor.ExecContext(ctx, `
		UPDATE administrative_order_details SET is_active = false, cancelled_at = $2 WHERE document_id = $1
	`, id, cancelledAt); err != nil {
		return fmt.Errorf("failed to cancel administrative order by link: %w", err)
	}
	return nil
}

func (r *LinkRepository) DeleteWithOutbox(ctx context.Context, id uuid.UUID, effects []models.OutboxEvent) error {
	if r.outbox == nil {
		return ErrOutboxNotConfigured
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `DELETE FROM document_links WHERE id = $1`, id)
	if err != nil {
		return err
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if deleted > 0 {
		if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// GetByID — получить связь по ID
func (r *LinkRepository) GetByID(ctx context.Context, id uuid.UUID) (*models.DocumentLink, error) {
	query := `
		SELECT l.id, ds.kind, l.source_document_id, dt.kind, l.target_document_id, l.link_type
		FROM document_links l
		JOIN documents ds ON ds.id = l.source_document_id
		JOIN documents dt ON dt.id = l.target_document_id
		WHERE l.id = $1
	`
	var l models.DocumentLink
	err := r.db.QueryRowContext(ctx, query, id).Scan(&l.ID, &l.SourceKind, &l.SourceID, &l.TargetKind, &l.TargetID, &l.LinkType)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &l, nil
}

// GetByDocumentID — получить все связи, где документ является источником или целью
func (r *LinkRepository) GetByDocumentID(ctx context.Context, docID uuid.UUID) ([]models.DocumentLink, error) {
	query := `
		SELECT 
			l.id, ds.kind, l.source_document_id,
			dt.kind, l.target_document_id,
			l.link_type,
			ds.registration_number as source_number,
			dt.registration_number as target_number,
			ds.content as source_subject,
			dt.content as target_subject
		FROM document_links l
		JOIN documents ds ON ds.id = l.source_document_id
		JOIN documents dt ON dt.id = l.target_document_id
		WHERE l.source_document_id = $1 OR l.target_document_id = $1
		ORDER BY l.created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, docID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	links := make([]models.DocumentLink, 0)
	for rows.Next() {
		var l models.DocumentLink
		var sourceNum, targetNum, sourceSubj, targetSubj sql.NullString
		if err := rows.Scan(
			&l.ID, &l.SourceKind, &l.SourceID,
			&l.TargetKind, &l.TargetID,
			&l.LinkType,
			&sourceNum, &targetNum, &sourceSubj, &targetSubj,
		); err != nil {
			return nil, err
		}

		if sourceNum.Valid {
			l.SourceNumber = sourceNum.String
		}
		if targetNum.Valid {
			l.TargetNumber = targetNum.String
		}
		if sourceSubj.Valid {
			l.SourceSubject = sourceSubj.String
		}
		if targetSubj.Valid {
			l.TargetSubject = targetSubj.String
		}

		links = append(links, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return links, nil
}

// GetGraph — получить связанный граф документов с помощью рекурсивного CTE.
// Находит все документы, связанные с rootID, обходя оба направления
func (r *LinkRepository) GetGraph(ctx context.Context, rootID uuid.UUID) ([]models.DocumentLink, error) {
	// UNION visits each document once, including when the component contains cycles.
	query := `
		WITH RECURSIVE reachable(id) AS (
			SELECT $1::uuid
			UNION
			SELECT neighbor.id
			FROM reachable r
			CROSS JOIN LATERAL (
				SELECT target_document_id AS id FROM document_links WHERE source_document_id = r.id
				UNION ALL
				SELECT source_document_id AS id FROM document_links WHERE target_document_id = r.id
			) neighbor
		)
		SELECT l.id, ds.kind, l.source_document_id, dt.kind, l.target_document_id, l.link_type
		FROM reachable r
		JOIN document_links l ON l.source_document_id = r.id
		JOIN documents ds ON ds.id = l.source_document_id
		JOIN documents dt ON dt.id = l.target_document_id
	`

	rows, err := r.db.QueryContext(ctx, query, rootID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	links := make([]models.DocumentLink, 0)
	for rows.Next() {
		var l models.DocumentLink
		if err := rows.Scan(
			&l.ID, &l.SourceKind, &l.SourceID,
			&l.TargetKind, &l.TargetID,
			&l.LinkType,
		); err != nil {
			return nil, err
		}
		links = append(links, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return links, nil
}
