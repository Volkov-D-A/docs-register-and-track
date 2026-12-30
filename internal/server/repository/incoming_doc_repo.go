package repository

import (
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

// IncomingDocumentRepository предоставляет методы для работы с входящими документами в БД.
type IncomingDocumentRepository struct {
	db     *database.DB
	outbox *OutboxRepository
}

func (r *IncomingDocumentRepository) SetOutbox(outbox *OutboxRepository) { r.outbox = outbox }

// NewIncomingDocumentRepository создает новый экземпляр IncomingDocumentRepository.
func NewIncomingDocumentRepository(db *database.DB) *IncomingDocumentRepository {
	return &IncomingDocumentRepository{db: db}
}

// incomingDocSelectBase — базовый SELECT с JOIN'ами для входящих документов.
const incomingDocSelectBase = `
	SELECT d.id, d.nomenclature_id, concat_ws(' — ', nullif(n.index,''), n.name),
		d.registration_number, d.registration_date,
		d.document_type,
		d.content, d.pages_count, d.attachment_pages_count,
		COALESCE(inc.sender_signatory,''), COALESCE(signer_org.name,''),
		u.full_name,
		d.created_at, d.updated_at
	FROM documents d
	JOIN incoming_document_details inc ON inc.document_id = d.id
    LEFT JOIN organizations signer_org ON signer_org.id=inc.signatory_org_id
	LEFT JOIN nomenclature n ON d.nomenclature_id = n.id
	LEFT JOIN users u ON d.created_by = u.id`

// scanIncomingDoc сканирует строку результата в структуру IncomingDocument.
func scanIncomingDoc(scanner interface{ Scan(...interface{}) error }) (*models.IncomingDocument, error) {
	doc := &models.IncomingDocument{}
	err := scanner.Scan(
		&doc.ID, &doc.NomenclatureID, &doc.NomenclatureName,
		&doc.IncomingNumber, &doc.IncomingDate,
		&doc.DocumentTypeID,
		&doc.Content, &doc.PagesCount, &doc.AttachmentPagesCount,
		&doc.SenderSignatory, &doc.SignatoryOrganization,
		&doc.CreatedByName,
		&doc.CreatedAt, &doc.UpdatedAt,
	)
	return doc, err
}

// incomingResolution contains only the first resolution's displayed text.
// Identity and position remain in SQL ordering, not in the read projection.
type incomingResolution struct {
	Resolution          *string
	ResolutionAuthor    *string
	ResolutionExecutors *string
}

func (r *IncomingDocumentRepository) loadResolution(documentID uuid.UUID) (*incomingResolution, error) {
	resolution := &incomingResolution{}
	err := r.db.QueryRow(`
		SELECT resolution, resolution_author, resolution_executors
		FROM document_resolutions
		WHERE document_id = $1
		ORDER BY position, created_at, id
		LIMIT 1
	`, documentID).Scan(
		&resolution.Resolution, &resolution.ResolutionAuthor, &resolution.ResolutionExecutors,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get document resolution: %w", err)
	}
	return resolution, nil
}

func loadFirstDocumentResolutionsByDocumentIDs(db interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}, documentIDs []uuid.UUID) (map[uuid.UUID]*incomingResolution, error) {
	result := make(map[uuid.UUID]*incomingResolution, len(documentIDs))
	if len(documentIDs) == 0 {
		return result, nil
	}

	rows, err := db.Query(`
		SELECT document_id, resolution, resolution_author, resolution_executors
		FROM (
			SELECT id, document_id, resolution, resolution_author, resolution_executors, position,
				ROW_NUMBER() OVER (PARTITION BY document_id ORDER BY position, created_at, id) AS rn
			FROM document_resolutions
			WHERE document_id = ANY($1)
		) ranked
		WHERE rn = 1
		ORDER BY document_id, position, id
	`, pq.Array(documentIDs))
	if err != nil {
		return nil, fmt.Errorf("failed to batch load first document resolutions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		item := &incomingResolution{}
		var documentID uuid.UUID
		if err := rows.Scan(
			&documentID, &item.Resolution, &item.ResolutionAuthor, &item.ResolutionExecutors,
		); err != nil {
			return nil, fmt.Errorf("scan first document resolution error: %w", err)
		}
		result[documentID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("first document resolutions rows error: %w", err)
	}

	return result, nil
}

func applyResolution(doc *models.IncomingDocument, resolution *incomingResolution) {
	if doc == nil || resolution == nil {
		return
	}
	doc.Resolution = resolution.Resolution
	doc.ResolutionAuthor = resolution.ResolutionAuthor
	doc.ResolutionExecutors = resolution.ResolutionExecutors
}

func loadDocumentResolutions(db interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}, documentID uuid.UUID) ([]models.DocumentResolution, error) {
	rows, err := db.Query(`
		SELECT id, document_id, resolution, resolution_author, resolution_executors, position
		FROM document_resolutions
		WHERE document_id = $1
		ORDER BY position, created_at, id
	`, documentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get document resolutions: %w", err)
	}
	defer rows.Close()

	items := make([]models.DocumentResolution, 0)
	for rows.Next() {
		var item models.DocumentResolution
		if err := rows.Scan(
			&item.ID, &item.DocumentID, &item.Resolution,
			&item.ResolutionAuthor, &item.ResolutionExecutors, &item.Position,
		); err != nil {
			return nil, fmt.Errorf("scan document resolution error: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("document resolutions rows error: %w", err)
	}

	return items, nil
}

func loadDocumentResolutionsByDocumentIDs(db interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}, documentIDs []uuid.UUID) (map[uuid.UUID][]models.DocumentResolution, error) {
	result := make(map[uuid.UUID][]models.DocumentResolution, len(documentIDs))
	if len(documentIDs) == 0 {
		return result, nil
	}

	rows, err := db.Query(`
		SELECT id, document_id, resolution, resolution_author, resolution_executors, position
		FROM document_resolutions
		WHERE document_id = ANY($1)
		ORDER BY document_id, position, created_at, id
	`, pq.Array(documentIDs))
	if err != nil {
		return nil, fmt.Errorf("failed to batch load document resolutions: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item models.DocumentResolution
		if err := rows.Scan(
			&item.ID, &item.DocumentID, &item.Resolution,
			&item.ResolutionAuthor, &item.ResolutionExecutors, &item.Position,
		); err != nil {
			return nil, fmt.Errorf("scan document resolution error: %w", err)
		}
		result[item.DocumentID] = append(result[item.DocumentID], item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("document resolutions rows error: %w", err)
	}

	return result, nil
}

func loadDocumentCorrespondents(db interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}, documentID uuid.UUID) ([]models.DocumentCorrespondentRegistration, error) {
	rows, err := db.Query(`
		SELECT cr.id, cr.document_id, cr.registration_number, cr.registration_date,
			cr.correspondent_org_id, o.name, cr.position
		FROM document_correspondent_registrations cr
		JOIN organizations o ON o.id = cr.correspondent_org_id
		WHERE cr.document_id = $1
		ORDER BY cr.position, cr.created_at, cr.id
	`, documentID)
	if err != nil {
		return nil, fmt.Errorf("failed to get document correspondents: %w", err)
	}
	defer rows.Close()

	items := make([]models.DocumentCorrespondentRegistration, 0)
	for rows.Next() {
		var item models.DocumentCorrespondentRegistration
		if err := rows.Scan(
			&item.ID, &item.DocumentID, &item.RegistrationNumber, &item.RegistrationDate,
			&item.CorrespondentOrgID, &item.CorrespondentName, &item.Position,
		); err != nil {
			return nil, fmt.Errorf("scan document correspondent error: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("document correspondents rows error: %w", err)
	}

	return items, nil
}

func loadDocumentCorrespondentsByDocumentIDs(db interface {
	Query(query string, args ...interface{}) (*sql.Rows, error)
}, documentIDs []uuid.UUID) (map[uuid.UUID][]models.DocumentCorrespondentRegistration, error) {
	result := make(map[uuid.UUID][]models.DocumentCorrespondentRegistration, len(documentIDs))
	if len(documentIDs) == 0 {
		return result, nil
	}

	rows, err := db.Query(`
		SELECT cr.id, cr.document_id, cr.registration_number, cr.registration_date,
			cr.correspondent_org_id, o.name, cr.position
		FROM document_correspondent_registrations cr
		JOIN organizations o ON o.id = cr.correspondent_org_id
		WHERE cr.document_id = ANY($1)
		ORDER BY cr.document_id, cr.position, cr.created_at, cr.id
	`, pq.Array(documentIDs))
	if err != nil {
		return nil, fmt.Errorf("failed to batch load document correspondents: %w", err)
	}
	defer rows.Close()

	for rows.Next() {
		var item models.DocumentCorrespondentRegistration
		if err := rows.Scan(
			&item.ID, &item.DocumentID, &item.RegistrationNumber, &item.RegistrationDate,
			&item.CorrespondentOrgID, &item.CorrespondentName, &item.Position,
		); err != nil {
			return nil, fmt.Errorf("scan document correspondent error: %w", err)
		}
		result[item.DocumentID] = append(result[item.DocumentID], item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("document correspondents rows error: %w", err)
	}

	return result, nil
}

func replaceCorrespondents(tx *sql.Tx, documentID uuid.UUID, items []models.DocumentCorrespondentRegistration) error {
	organizations := make(map[string]uuid.UUID)
	for _, item := range items {
		if item.CorrespondentOrgID == uuid.Nil {
			organizations[item.CorrespondentName] = uuid.Nil
		}
	}
	// Resolve names in a consistent order when concurrent commands create the same set.
	for _, name := range slices.Sorted(maps.Keys(organizations)) {
		org, err := findOrCreateOrganization(tx, name)
		if err != nil {
			return fmt.Errorf("ошибка корреспондента: %w", err)
		}
		organizations[name] = org.ID
	}

	if _, err := tx.Exec(`DELETE FROM document_correspondent_registrations WHERE document_id = $1`, documentID); err != nil {
		return fmt.Errorf("failed to clear document correspondents: %w", err)
	}

	for i, item := range items {
		orgID := item.CorrespondentOrgID
		if orgID == uuid.Nil {
			orgID = organizations[item.CorrespondentName]
		}
		position := item.Position
		if position <= 0 {
			position = i + 1
		}
		if _, err := tx.Exec(`
			INSERT INTO document_correspondent_registrations (
				document_id, registration_number, registration_date, correspondent_org_id, position
			) VALUES ($1, $2, $3, $4, $5)
		`, documentID, item.RegistrationNumber, item.RegistrationDate, orgID, position); err != nil {
			return fmt.Errorf("failed to save document correspondent: %w", err)
		}
	}

	return nil
}

func replaceResolution(tx *sql.Tx, documentID uuid.UUID, resolution, author, executors *string) error {
	if resolution == nil && author == nil && executors == nil {
		return replaceResolutions(tx, documentID, nil)
	}

	return replaceResolutions(tx, documentID, []models.DocumentResolution{{
		Resolution:          resolution,
		ResolutionAuthor:    author,
		ResolutionExecutors: executors,
		Position:            1,
	}})
}

func replaceResolutions(tx *sql.Tx, documentID uuid.UUID, items []models.DocumentResolution) error {
	if _, err := tx.Exec(`DELETE FROM document_resolutions WHERE document_id = $1`, documentID); err != nil {
		return fmt.Errorf("failed to clear document resolutions: %w", err)
	}

	for i, item := range items {
		position := item.Position
		if position <= 0 {
			position = i + 1
		}
		if _, err := tx.Exec(`
		INSERT INTO document_resolutions (
			document_id, resolution, resolution_author, resolution_executors, position
		) VALUES ($1, $2, $3, $4, $5)
	`, documentID, item.Resolution, item.ResolutionAuthor, item.ResolutionExecutors, position); err != nil {
			return fmt.Errorf("failed to save document resolution: %w", err)
		}
	}

	return nil
}

// GetList возвращает список входящих документов с учетом фильтрации и пагинации.
func incomingDocumentListQuery(filter models.DocumentFilter) (string, []any, error) {
	where := []string{"1=1"}
	args := []interface{}{}
	argIdx := 1

	where = append(where, "d.kind = 'incoming_letter'")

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
		where = append(where, fmt.Sprintf(`EXISTS (
			SELECT 1
			FROM document_correspondent_registrations cr
			WHERE cr.document_id = d.id AND cr.correspondent_org_id = $%d
		)`, argIdx))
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
		where = append(where, fmt.Sprintf(`(
			d.content ILIKE $%d
			OR d.registration_number ILIKE $%d
			OR EXISTS (
				SELECT 1
				FROM document_correspondent_registrations cr
				WHERE cr.document_id = d.id AND cr.registration_number ILIKE $%d
			)
		)`, argIdx, argIdx, argIdx))
		args = append(args, "%"+filter.Search+"%")
		argIdx++
	}
	if filter.IncomingNumber != "" {
		where = append(where, fmt.Sprintf("d.registration_number ILIKE $%d", argIdx))
		args = append(args, "%"+filter.IncomingNumber+"%")
		argIdx++
	}
	if filter.OutgoingNumber != "" {
		where = append(where, fmt.Sprintf(`EXISTS (
			SELECT 1
			FROM document_correspondent_registrations cr
			WHERE cr.document_id = d.id AND cr.registration_number ILIKE $%d
		)`, argIdx))
		args = append(args, "%"+filter.OutgoingNumber+"%")
		argIdx++
	}
	if filter.SenderName != "" {
		where = append(where, fmt.Sprintf(`EXISTS (
			SELECT 1
			FROM document_correspondent_registrations cr
			JOIN organizations o ON o.id = cr.correspondent_org_id
			WHERE cr.document_id = d.id AND o.name ILIKE $%d
		)`, argIdx))
		args = append(args, "%"+filter.SenderName+"%")
		argIdx++
	}
	if filter.OutgoingDateFrom != "" {
		where = append(where, fmt.Sprintf(`EXISTS (
			SELECT 1
			FROM document_correspondent_registrations cr
			WHERE cr.document_id = d.id AND cr.registration_date >= $%d
		)`, argIdx))
		args = append(args, filter.OutgoingDateFrom)
		argIdx++
	}
	if filter.OutgoingDateTo != "" {
		where = append(where, fmt.Sprintf(`EXISTS (
			SELECT 1
			FROM document_correspondent_registrations cr
			WHERE cr.document_id = d.id AND cr.registration_date <= $%d
		)`, argIdx))
		args = append(args, filter.OutgoingDateTo)
		argIdx++
	}
	if filter.NoResolution {
		where = append(where, `NOT EXISTS (
			SELECT 1
			FROM document_resolutions dr
			WHERE dr.document_id = d.id
			  AND dr.resolution IS NOT NULL
			  AND btrim(dr.resolution) <> ''
		)`)
	} else if filter.Resolution != "" {
		where = append(where, fmt.Sprintf(`EXISTS (
			SELECT 1
			FROM document_resolutions dr
			WHERE dr.document_id = d.id AND dr.resolution ILIKE $%d
		)`, argIdx))
		args = append(args, "%"+filter.Resolution+"%")
		argIdx++
	}

	if err := applyDocumentCursor(&where, &args, &argIdx, filter.Cursor); err != nil {
		return "", nil, err
	}
	query := fmt.Sprintf(`%s
		WHERE %s
		ORDER BY d.created_at DESC, d.id DESC
		LIMIT $%d
	`, incomingDocSelectBase, strings.Join(where, " AND "), argIdx)
	return query, append(args, filter.PageSize+1), nil
}

func (r *IncomingDocumentRepository) GetList(filter models.DocumentFilter) (*models.CursorResult[models.IncomingDocument], error) {
	_, filter.PageSize = normalizePagination(1, filter.PageSize)
	dataQuery, args, err := incomingDocumentListQuery(filter)
	if err != nil {
		return nil, err
	}

	rows, err := r.db.Query(dataQuery, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get incoming documents: %w", err)
	}
	defer rows.Close()

	items := make([]models.IncomingDocument, 0)
	documentIDs := make([]uuid.UUID, 0)
	for rows.Next() {
		doc, err := scanIncomingDoc(rows)
		if err != nil {
			return nil, fmt.Errorf("scan error: %w", err)
		}
		documentIDs = append(documentIDs, doc.ID)
		items = append(items, *doc)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("rows iteration error: %w", err)
	}
	hasMore := len(items) > filter.PageSize
	if hasMore {
		items = items[:filter.PageSize]
		documentIDs = documentIDs[:filter.PageSize]
	}
	if len(documentIDs) > 0 {
		correspondentsByDocumentID, err := loadDocumentCorrespondentsByDocumentIDs(r.db, documentIDs)
		if err != nil {
			return nil, err
		}
		resolutionsByDocumentID, err := loadFirstDocumentResolutionsByDocumentIDs(r.db, documentIDs)
		if err != nil {
			return nil, err
		}
		for i := range items {
			items[i].Correspondents = correspondentsByDocumentID[items[i].ID]
			applyResolution(&items[i], resolutionsByDocumentID[items[i].ID])
		}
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
	return &models.CursorResult[models.IncomingDocument]{
		Items:      items,
		PageSize:   filter.PageSize,
		NextCursor: nextCursor,
		HasMore:    hasMore,
	}, nil
}

// GetByID возвращает входящий документ по его ID.
func (r *IncomingDocumentRepository) GetByID(id uuid.UUID) (*models.IncomingDocument, error) {
	query := incomingDocSelectBase + " WHERE d.id = $1"
	doc, err := scanIncomingDoc(r.db.QueryRow(query, id))

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get incoming document: %w", err)
	}

	doc.Correspondents, err = loadDocumentCorrespondents(r.db, doc.ID)
	if err != nil {
		return nil, err
	}
	resolution, err := r.loadResolution(doc.ID)
	if err != nil {
		return nil, err
	}
	applyResolution(doc, resolution)

	return doc, nil
}

// GetByIDs returns the partial card fields used by link graph nodes.
// GetByID and GetList retain the full document projection.
func (r *IncomingDocumentRepository) GetByIDs(ids []uuid.UUID) ([]models.IncomingDocument, error) {
	if len(ids) == 0 {
		return []models.IncomingDocument{}, nil
	}
	rows, err := r.db.Query(`
        SELECT d.id, d.registration_number, d.registration_date, d.content, COALESCE(correspondent.name, '')
        FROM documents d
        JOIN incoming_document_details inc ON inc.document_id = d.id
        LEFT JOIN LATERAL (
            SELECT o.name
            FROM document_correspondent_registrations cr
            JOIN organizations o ON o.id = cr.correspondent_org_id
            WHERE cr.document_id = d.id
            ORDER BY cr.position, cr.created_at, cr.id
            LIMIT 1
        ) correspondent ON true
        WHERE d.id = ANY($1) AND d.kind = $2
        ORDER BY d.id
    `, pq.Array(ids), models.DocumentKindIncomingLetter)
	if err != nil {
		return nil, fmt.Errorf("failed to get incoming documents by IDs: %w", err)
	}
	defer rows.Close()
	items := make([]models.IncomingDocument, 0, len(ids))
	for rows.Next() {
		var doc models.IncomingDocument
		var sender string
		if err := rows.Scan(&doc.ID, &doc.IncomingNumber, &doc.IncomingDate, &doc.Content, &sender); err != nil {
			return nil, err
		}
		if sender != "" {
			doc.Correspondents = []models.DocumentCorrespondentRegistration{{CorrespondentName: sender}}
		}
		items = append(items, doc)
	}
	return items, rows.Err()
}

func (r *IncomingDocumentRepository) CreateWithJournal(req models.CreateIncomingDocRequest, journalAction, journalDetailsFormat string) (*models.IncomingDocument, error) {
	req.DocumentTypeID = models.NormalizeDocumentType(req.DocumentTypeID)
	if !models.IsAllowedDocumentType(req.DocumentTypeID) {
		return nil, models.NewBadRequest("неверный тип документа")
	}

	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()
	commandOperation := "documents.register:" + string(models.DocumentKindIncomingLetter)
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
		registration, err = resolveAdminRegistrationNumberTx(tx, r.outbox, req.CreatedBy, models.DocumentKindIncomingLetter, req.NomenclatureID, *req.AdminNumberOverride)
	} else {
		registration, err = resolveRegistrationNumberTx(tx, models.DocumentKindIncomingLetter, req.NomenclatureID, req.IncomingNumber)
	}
	if err != nil {
		return nil, err
	}

	req.IncomingNumber = registration

	var id uuid.UUID
	err = tx.QueryRow(`
		INSERT INTO documents (kind, nomenclature_id, registration_number, registration_date, document_type, content, pages_count, attachment_pages_count, created_by) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)RETURNING id
	`,
		models.DocumentKindIncomingLetter, req.NomenclatureID, req.IncomingNumber, req.IncomingDate, req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.CreatedBy,
	).Scan(&id)
	if err != nil {

		if isUniqueViolation(err, "idx_documents_case_registration_number") {
			return nil, models.NewConflict("документ с таким регистрационным номером уже существует")
		}
		return nil, fmt.Errorf("failed to create document root: %w", err)
	}

	if err := replaceCorrespondents(tx, id, req.Correspondents); err != nil {
		return nil, err
	}
	orgID, err := resolveIncomingSignatory(tx, req.Correspondents, req.SenderSignatory, req.SignatoryOrganization)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`
		INSERT INTO incoming_document_details (document_id, sender_signatory, signatory_org_id) VALUES ($1, NULLIF($2,''), $3)`,
		id,
		req.SenderSignatory, orgID,
	); err != nil {
		return nil, fmt.Errorf("failed to create incoming document details: %w", err)
	}

	if err := replaceResolution(tx, id, req.Resolution, req.ResolutionAuthor, req.ResolutionExecutors); err != nil {
		return nil, err
	}
	if err := enqueueDocumentCreationJournalTx(r.outbox, tx, id, req.CreatedBy, "incoming:"+id.String()+":create:journal", journalAction, journalDetailsFormat, req.IncomingNumber); err != nil {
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

func (r *IncomingDocumentRepository) UpdateWithOutbox(req models.UpdateIncomingDocRequest, effects []models.OutboxEvent) (*models.IncomingDocument, error) {
	req.DocumentTypeID = models.NormalizeDocumentType(req.DocumentTypeID)
	if !models.IsAllowedDocumentType(req.DocumentTypeID) {
		return nil, models.NewBadRequest("неверный тип документа")
	}

	tx, err := r.db.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer tx.Rollback()
	commandOperation := "documents.update:" + string(models.DocumentKindIncomingLetter)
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
	if err := consumeDocumentEdit(tx, req.ID, req.ActorID, models.DocumentKindIncomingLetter, req.EditKey, req.EditVersion); err != nil {
		return nil, err
	}

	if _, err = tx.Exec(`
		UPDATE documents SET
			document_type = $1,
			content = $2,
			pages_count = $3,
			attachment_pages_count = $4,
			updated_at = CURRENT_TIMESTAMP
		WHERE id = $5 AND kind = $6
	`,
		req.DocumentTypeID, req.Content, req.PagesCount, req.AttachmentPagesCount, req.ID, models.DocumentKindIncomingLetter,
	); err != nil {
		return nil, fmt.Errorf("failed to update document root: %w", err)
	}

	if err := replaceCorrespondents(tx, req.ID, req.Correspondents); err != nil {
		return nil, err
	}
	orgID, err := resolveIncomingSignatory(tx, req.Correspondents, req.SenderSignatory, req.SignatoryOrganization)
	if err != nil {
		return nil, err
	}
	if _, err = tx.Exec(`
		UPDATE incoming_document_details SET
			sender_signatory = NULLIF($1,''), signatory_org_id=$3
		WHERE document_id = $2
	`,
		req.SenderSignatory,
		req.ID, orgID,
	); err != nil {
		return nil, fmt.Errorf("failed to update incoming document details: %w", err)
	}

	if err := saveEditExecutors(tx, req.ResolutionExecutors); err != nil {
		return nil, err
	}
	if err := replaceResolution(tx, req.ID, req.Resolution, req.ResolutionAuthor, req.ResolutionExecutors); err != nil {
		return nil, err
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

func saveEditExecutors(tx *sql.Tx, executors *string) error {
	if executors == nil {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO resolution_executors(name)
 SELECT DISTINCT btrim(name) FROM unnest(string_to_array($1, '; ')) AS t(name)
 WHERE btrim(name)<>'' ORDER BY 1 ON CONFLICT(name) DO NOTHING`, *executors)
	return err
}
