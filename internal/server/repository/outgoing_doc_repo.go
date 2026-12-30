package repository

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

// OutgoingDocumentRepository предоставляет методы для работы с исходящими документами в БД.
type OutgoingDocumentRepository struct {
	db     *database.DB
	outbox *OutboxRepository
}

func (r *OutgoingDocumentRepository) SetOutbox(outbox *OutboxRepository) { r.outbox = outbox }

// NewOutgoingDocumentRepository создает новый экземпляр OutgoingDocumentRepository.
func NewOutgoingDocumentRepository(db *database.DB) *OutgoingDocumentRepository {
	return &OutgoingDocumentRepository{db: db}
}

// GetList возвращает список исходящих документов с учетом фильтрации и пагинации.
func (r *OutgoingDocumentRepository) GetList(filter models.OutgoingDocumentFilter) (*models.CursorResult[models.OutgoingDocument], error) {
	where := []string{"1=1"}
	args := []interface{}{}
	argIdx := 1

	where = append(where, "d.kind = 'outgoing_letter'")

	scope := documentListAccessScope(filter.AccessScope)
	applyDocumentListAccess(&where, &args, &argIdx, scope)

	if len(filter.NomenclatureIDs) > 0 {
		where = append(where, fmt.Sprintf("d.nomenclature_id = ANY($%d)", argIdx))
		args = append(args, pq.Array(filter.NomenclatureIDs))
		argIdx++
	}
	if filter.DocumentTypeID != "" {
		where = append(where, fmt.Sprintf("d.document_type = $%d", argIdx))
		args = append(args, filter.DocumentTypeID)
		argIdx++
	}
	if filter.OrgID != "" {
		where = append(where, fmt.Sprintf("out.recipient_org_id = $%d", argIdx))
		args = append(args, filter.OrgID)
		argIdx++
	}
	if filter.DateFrom != "" {
		where = append(where, fmt.Sprintf("d.registration_date >= $%d", argIdx))
		args = append(args, filter.DateFrom)
		argIdx++
	}
	if filter.DateTo != "" {
		where = append(where, fmt.Sprintf("d.registration_date <= $%d", argIdx))
		args = append(args, filter.DateTo)
		argIdx++
	}
	if filter.Search != "" {
		where = append(where, fmt.Sprintf("(d.content ILIKE $%d OR d.registration_number ILIKE $%d)", argIdx, argIdx))
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}
	if filter.OutgoingNumber != "" {
		where = append(where, fmt.Sprintf("d.registration_number ILIKE $%d", argIdx))
		args = append(args, "%"+filter.OutgoingNumber+"%")
		argIdx++
	}
	if filter.RecipientName != "" {
		where = append(where, fmt.Sprintf("EXISTS (SELECT 1 FROM organizations o WHERE o.id = out.recipient_org_id AND o.name ILIKE $%d)", argIdx))
		args = append(args, "%"+filter.RecipientName+"%")
		argIdx++
	}

	if err := applyDocumentCursor(&where, &args, &argIdx, filter.Cursor); err != nil {
		return nil, err
	}
	_, filter.PageSize = normalizePagination(1, filter.PageSize)
	whereClause := strings.Join(where, " AND ")

	limit := filter.PageSize + 1
	query := fmt.Sprintf(`
		SELECT 
			d.id, d.nomenclature_id, concat_ws(' — ', nullif(n.index,''), n.name) as nomenclature_name,
			d.registration_number, d.registration_date,
			d.document_type,
			d.content, d.pages_count, d.attachment_pages_count,
			COALESCE(out.sender_signatory,''), COALESCE(out.sender_executor,''),
			out.recipient_org_id, ro.name as recipient_org_name, COALESCE(out.addressee,''),
			u.full_name as created_by_name,
			d.created_at, d.updated_at
		FROM documents d
		JOIN outgoing_document_details out ON out.document_id = d.id
		JOIN nomenclature n ON d.nomenclature_id = n.id
		JOIN organizations ro ON out.recipient_org_id = ro.id
		JOIN users u ON d.created_by = u.id
		WHERE %s
		ORDER BY d.created_at DESC, d.id DESC
		LIMIT $%d
	`, whereClause, argIdx)
	args = append(args, limit)

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get outgoing documents: %w", err)
	}
	defer rows.Close()

	items := make([]models.OutgoingDocument, 0)
	for rows.Next() {
		var doc models.OutgoingDocument
		err := rows.Scan(
			&doc.ID, &doc.NomenclatureID, &doc.NomenclatureName,
			&doc.OutgoingNumber, &doc.OutgoingDate,
			&doc.DocumentTypeID,
			&doc.Content, &doc.PagesCount, &doc.AttachmentPagesCount,
			&doc.SenderSignatory, &doc.SenderExecutor,
			&doc.RecipientOrgID, &doc.RecipientOrgName, &doc.Addressee,
			&doc.CreatedByName,
			&doc.CreatedAt, &doc.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		items = append(items, doc)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	hasMore := len(items) > filter.PageSize
	if hasMore {
		items = items[:filter.PageSize]
	}
	nextCursor := ""
	if hasMore {
		var err error
		last := items[len(items)-1]
		nextCursor, err = models.EncodeDocumentCursor(last.CreatedAt, last.ID)
		if err != nil {
			return nil, err
		}
	}
	return &models.CursorResult[models.OutgoingDocument]{
		Items:      items,
		PageSize:   filter.PageSize,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// GetByID возвращает исходящий документ по его ID.
func (r *OutgoingDocumentRepository) GetByID(id uuid.UUID) (*models.OutgoingDocument, error) {
	var doc models.OutgoingDocument
	err := r.db.QueryRow(`
		SELECT 
			d.id, d.nomenclature_id, concat_ws(' — ', nullif(n.index,''), n.name) as nomenclature_name,
			d.registration_number, d.registration_date,
			d.document_type,
			d.content, d.pages_count, d.attachment_pages_count,
			COALESCE(out.sender_signatory,''), COALESCE(out.sender_executor,''),
			out.recipient_org_id, ro.name as recipient_org_name, COALESCE(out.addressee,''),
			u.full_name as created_by_name,
			d.created_at, d.updated_at
		FROM documents d
		JOIN outgoing_document_details out ON out.document_id = d.id
		JOIN nomenclature n ON d.nomenclature_id = n.id
		JOIN organizations ro ON out.recipient_org_id = ro.id
		JOIN users u ON d.created_by = u.id
		WHERE d.id = $1 AND d.kind = $2
	`, id, models.DocumentKindOutgoingLetter).Scan(
		&doc.ID, &doc.NomenclatureID, &doc.NomenclatureName,
		&doc.OutgoingNumber, &doc.OutgoingDate,
		&doc.DocumentTypeID,
		&doc.Content, &doc.PagesCount, &doc.AttachmentPagesCount,
		&doc.SenderSignatory, &doc.SenderExecutor,
		&doc.RecipientOrgID, &doc.RecipientOrgName, &doc.Addressee,
		&doc.CreatedByName,
		&doc.CreatedAt, &doc.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get outgoing document: %w", err)
	}

	return &doc, nil
}

// GetByIDs returns the partial card fields used by link graph nodes.
// GetByID and GetList retain the full document projection.
func (r *OutgoingDocumentRepository) GetByIDs(ids []uuid.UUID) ([]models.OutgoingDocument, error) {
	if len(ids) == 0 {
		return []models.OutgoingDocument{}, nil
	}
	rows, err := r.db.Query(`
        SELECT d.id, d.registration_number, d.registration_date, d.content, ro.name
        FROM documents d
        JOIN outgoing_document_details out ON out.document_id = d.id
        JOIN organizations ro ON out.recipient_org_id = ro.id
        WHERE d.id = ANY($1) AND d.kind = $2
        ORDER BY d.id
    `, pq.Array(ids), models.DocumentKindOutgoingLetter)
	if err != nil {
		return nil, fmt.Errorf("failed to get outgoing documents by IDs: %w", err)
	}
	defer rows.Close()
	items := make([]models.OutgoingDocument, 0, len(ids))
	for rows.Next() {
		var doc models.OutgoingDocument
		if err := rows.Scan(&doc.ID, &doc.OutgoingNumber, &doc.OutgoingDate, &doc.Content, &doc.RecipientOrgName); err != nil {
			return nil, err
		}
		items = append(items, doc)
	}
	return items, rows.Err()
}

// CreateWithJournal records document registration and its journal entry in one
// transaction. The repository creates the document ID and registration number,
// so it is the only layer that can build this event before commit.
func (r *OutgoingDocumentRepository) CreateWithJournal(req models.CreateOutgoingDocRequest, journalAction, journalDetailsFormat string) (*models.OutgoingDocument, error) {
	req.DocumentTypeID = models.NormalizeDocumentType(req.DocumentTypeID)
	if !models.IsAllowedDocumentType(req.DocumentTypeID) {
		return nil, models.NewBadRequest("неверный тип документа")
	}

	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()
	commandOperation := "documents.register:" + string(models.DocumentKindOutgoingLetter)
	existingCommandID, err := reserveDocumentCommandTx(tx, req.CreatedBy, commandOperation, req.IdempotencyKey, req.CommandHash)
	if err != nil {
		return nil, err
	}
	if existingCommandID != uuid.Nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("failed to commit idempotent transaction: %w", err)
		}
		return r.GetByID(existingCommandID)
	}

	var registration string
	if req.AdminNumberOverride != nil {
		registration, err = resolveAdminRegistrationNumberTx(tx, r.outbox, req.CreatedBy, models.DocumentKindOutgoingLetter, req.NomenclatureID, *req.AdminNumberOverride)
	} else {
		registration, err = resolveRegistrationNumberTx(tx, models.DocumentKindOutgoingLetter, req.NomenclatureID, req.OutgoingNumber)
	}
	if err != nil {
		return nil, err
	}

	req.OutgoingNumber = registration

	var id uuid.UUID
	err = tx.QueryRow(`
		INSERT INTO documents (kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, attachment_pages_count, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)RETURNING id
	`,
		models.DocumentKindOutgoingLetter, req.NomenclatureID, req.OutgoingNumber, req.OutgoingDate, req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.CreatedBy,
	).Scan(&id)
	if err != nil {

		if isUniqueViolation(err, "idx_documents_case_registration_number") {
			return nil, models.NewConflict("документ с таким регистрационным номером уже существует")
		}
		return nil, fmt.Errorf("failed to create document root: %w", err)
	}

	recipientID, err := resolveOutgoingRecipient(tx, req.RecipientOrgID, req.RecipientOrgName)
	if err != nil {
		return nil, err
	}
	req.SenderExecutor = strings.TrimSpace(req.SenderExecutor)
	if err := saveLetterExecutor(tx, req.SenderExecutor); err != nil {
		return nil, err
	}
	if err := saveOrganizationContact(tx, recipientID, req.Addressee); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`
		INSERT INTO outgoing_document_details (document_id, sender_signatory, sender_executor, recipient_org_id, addressee) VALUES ($1, NULLIF($2,''), NULLIF($3,''), $4, NULLIF($5,''))`,
		id,
		req.SenderSignatory, req.SenderExecutor,
		recipientID, req.Addressee,
	); err != nil {
		return nil, fmt.Errorf("failed to create outgoing document details: %w", err)
	}
	if err := enqueueDocumentCreationJournalTx(r.outbox, tx, id, req.CreatedBy, "outgoing:"+id.String()+":create:journal", journalAction, journalDetailsFormat, req.OutgoingNumber); err != nil {
		return nil, err
	}
	if err := createRegistrationLinkTx(tx, r.outbox, id, req.CreatedBy, req.Link); err != nil {
		return nil, err
	}
	if err := completeDocumentCommandTx(tx, req.CreatedBy, commandOperation, req.IdempotencyKey, req.CommandHash, id); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return r.GetByID(id)
}

func resolveOutgoingRecipient(tx *sql.Tx, id uuid.UUID, name string) (uuid.UUID, error) {
	if id != uuid.Nil {
		return id, nil
	}
	organization, err := findOrCreateOrganization(tx, name)
	if err != nil {
		return uuid.Nil, fmt.Errorf("ошибка организации получателя: %w", err)
	}
	return organization.ID, nil
}

func (r *OutgoingDocumentRepository) UpdateWithOutbox(req models.UpdateOutgoingDocRequest, effects []models.OutboxEvent) (*models.OutgoingDocument, error) {
	req.DocumentTypeID = models.NormalizeDocumentType(req.DocumentTypeID)
	if !models.IsAllowedDocumentType(req.DocumentTypeID) {
		return nil, models.NewBadRequest("неверный тип документа")
	}

	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()
	commandOperation := "documents.update:" + string(models.DocumentKindOutgoingLetter)
	existingCommandID, err := reserveDocumentCommandTx(tx, req.ActorID, commandOperation, req.IdempotencyKey, req.CommandHash)
	if err != nil {
		return nil, err
	}
	if existingCommandID != uuid.Nil {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("failed to commit idempotent transaction: %w", err)
		}
		return r.GetByID(existingCommandID)
	}
	if err := consumeDocumentEdit(tx, req.ID, req.ActorID, models.DocumentKindOutgoingLetter, req.EditKey, req.EditVersion); err != nil {
		return nil, err
	}

	result, err := tx.Exec(`
		UPDATE documents SET
			document_type = $1,
			content = $2,
			pages_count = $3,
			attachment_pages_count = $4,
			registration_date = $5,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $6 AND kind = $7
	`,
		req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.OutgoingDate, req.ID, models.DocumentKindOutgoingLetter,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update document root: %w", err)
	}

	updated, err := result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("read outgoing document update result: %w", err)
	}
	if updated == 0 {
		return nil, models.NewNotFound("исходящее письмо не найдено")
	}

	recipientID, err := resolveOutgoingRecipient(tx, req.RecipientOrgID, req.RecipientOrgName)
	if err != nil {
		return nil, err
	}
	req.SenderExecutor = strings.TrimSpace(req.SenderExecutor)
	if err := saveLetterExecutor(tx, req.SenderExecutor); err != nil {
		return nil, err
	}
	if err := saveOrganizationContact(tx, recipientID, req.Addressee); err != nil {
		return nil, err
	}
	result, err = tx.Exec(`
		UPDATE outgoing_document_details SET
			sender_signatory = NULLIF($1,''),
			sender_executor = NULLIF($2,''),
			recipient_org_id = $3,
			addressee = NULLIF($4,'')
		WHERE document_id = $5
	`,
		req.SenderSignatory, req.SenderExecutor,
		recipientID, req.Addressee, req.ID,
	)
	if err != nil {
		return nil, fmt.Errorf("failed to update outgoing document details: %w", err)
	}
	updated, err = result.RowsAffected()
	if err != nil {
		return nil, fmt.Errorf("read outgoing details update result: %w", err)
	}
	if updated == 0 {
		return nil, fmt.Errorf("outgoing document %s has no details", req.ID)
	}
	if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
		return nil, err
	}
	if err := completeDocumentCommandTx(tx, req.ActorID, commandOperation, req.IdempotencyKey, req.CommandHash, req.ID); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit transaction: %w", err)
	}

	return r.GetByID(req.ID)
}

func saveLetterExecutor(tx *sql.Tx, name string) error {
	if name == "" {
		return nil
	}
	_, err := tx.Exec("INSERT INTO resolution_executors(name) VALUES($1) ON CONFLICT(name) DO NOTHING", name)
	return err
}
