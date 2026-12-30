package repository

import (
	"database/sql"
	"fmt"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
)

// NomenclatureRepository предоставляет методы для работы со справочником номенклатуры дел в БД.
type NomenclatureRepository struct {
	db     *database.DB
	outbox *OutboxRepository
}

func (r *NomenclatureRepository) SetOutbox(outbox *OutboxRepository) { r.outbox = outbox }

// NewNomenclatureRepository создает новый экземпляр NomenclatureRepository.
func NewNomenclatureRepository(db *database.DB) *NomenclatureRepository {
	return &NomenclatureRepository{db: db}
}

// GetAll возвращает список номенклатурных дел, с возможностью фильтрации по году и виду документа.
func (r *NomenclatureRepository) GetAll(year int, kindCode string) ([]models.Nomenclature, error) {
	query := `SELECT id, name, index, year, kind_codes, separator, numbering_mode, next_number, is_active
		FROM nomenclature WHERE 1=1`
	args := []interface{}{}
	argIdx := 1

	if year > 0 {
		query += fmt.Sprintf(" AND year = $%d", argIdx)
		args = append(args, year)
		argIdx++
	}
	if kindCode != "" {
		query += fmt.Sprintf(" AND $%d = ANY(kind_codes)", argIdx)
		args = append(args, kindCode)
		argIdx++
	}

	query += " ORDER BY index"

	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to get nomenclature: %w", err)
	}
	defer rows.Close()

	items := make([]models.Nomenclature, 0)
	for rows.Next() {
		var item models.Nomenclature
		if err := rows.Scan(
			&item.ID, &item.Name, &item.Index, &item.Year,
			pq.Array(&item.KindCodes), &item.Separator, &item.NumberingMode, &item.NextNumber, &item.IsActive,
		); err != nil {
			return nil, err
		}

		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// GetByID возвращает дело по его ID.
func (r *NomenclatureRepository) GetByID(id uuid.UUID) (*models.Nomenclature, error) {
	item := &models.Nomenclature{}
	err := r.db.QueryRow(`
		SELECT id, name, index, year, kind_codes, separator, numbering_mode, next_number, is_active
		FROM nomenclature WHERE id = $1
	`, id).Scan(
		&item.ID, &item.Name, &item.Index, &item.Year,
		pq.Array(&item.KindCodes), &item.Separator, &item.NumberingMode, &item.NextNumber, &item.IsActive,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get nomenclature by id: %w", err)
	}

	return item, nil
}

// CreateWithOutbox persists the nomenclature item and audit effects atomically.
func (r *NomenclatureRepository) CreateWithOutbox(name, index string, year int, kindCodes []string, separator, numberingMode string, startNumber int, effects []models.OutboxEvent) (*models.Nomenclature, error) {
	if startNumber < 1 {
		startNumber = 1
	}
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var id uuid.UUID
	if err := tx.QueryRow(`INSERT INTO nomenclature (name, index, year, kind_codes, separator, numbering_mode, next_number) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`, name, index, year, pq.Array(kindCodes), separator, numberingMode, startNumber).Scan(&id); err != nil {
		if isUniqueViolation(err, "") {
			return nil, models.NewConflict("дело с таким названием уже существует для одного из выбранных видов в этом году")
		}
		return nil, fmt.Errorf("failed to create nomenclature: %w", err)
	}
	if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return r.GetByID(id)
}

// UpdateWithOutbox persists the edit and audit effects atomically.
func (r *NomenclatureRepository) UpdateWithOutbox(id uuid.UUID, name, index string, year int, kindCodes []string, separator, numberingMode string, isActive bool, effects []models.OutboxEvent) (*models.Nomenclature, error) {
	tx, err := r.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// Document registration locks the same case before allocating a number.
	var currentYear int
	var retainsKinds bool
	err = tx.QueryRow(`SELECT year, kind_codes <@ $2::text[] FROM nomenclature WHERE id = $1 FOR UPDATE`, id, pq.Array(kindCodes)).Scan(&currentYear, &retainsKinds)
	if err == sql.ErrNoRows {
		return nil, models.NewNotFound("дело номенклатуры не найдено")
	}
	if err != nil {
		return nil, fmt.Errorf("failed to lock nomenclature: %w", err)
	}
	if year != currentYear || !retainsKinds {
		var invalidatesDocuments bool
		if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM documents WHERE nomenclature_id = $1
		AND ($2 OR NOT (kind = ANY($3::text[]))))`, id, year != currentYear, pq.Array(kindCodes)).Scan(&invalidatesDocuments); err != nil {
			return nil, fmt.Errorf("failed to check nomenclature use: %w", err)
		}
		if invalidatesDocuments {
			if year != currentYear {
				return nil, models.NewConflict("нельзя изменить год дела с зарегистрированными документами")
			}
			return nil, models.NewConflict("нельзя исключить вид документа, уже зарегистрированный в этом деле")
		}
	}

	item := &models.Nomenclature{}
	err = tx.QueryRow(`UPDATE nomenclature SET name = $1, index = $2, year = $3, kind_codes = $4, separator = $5, numbering_mode = $6, is_active = $7 WHERE id = $8
		RETURNING id, name, index, year, kind_codes, separator, numbering_mode, next_number, is_active`, name, index, year, pq.Array(kindCodes), separator, numberingMode, isActive, id).Scan(
		&item.ID, &item.Name, &item.Index, &item.Year,
		pq.Array(&item.KindCodes), &item.Separator, &item.NumberingMode, &item.NextNumber, &item.IsActive,
	)
	if err != nil {
		if isUniqueViolation(err, "") {
			return nil, models.NewConflict("дело с таким названием уже существует для одного из выбранных видов в этом году")
		}
		return nil, fmt.Errorf("failed to update nomenclature: %w", err)
	}
	if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return item, nil
}

// DeleteWithOutbox removes the item and persists audit effects atomically.
func (r *NomenclatureRepository) DeleteWithOutbox(id uuid.UUID, effects []models.OutboxEvent) error {
	tx, err := r.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`DELETE FROM nomenclature WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete nomenclature: %w", err)
	}
	deleted, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("read nomenclature deletion result: %w", err)
	}
	if deleted == 0 {
		return models.NewNotFound("дело номенклатуры не найдено")
	}
	if err := enqueueOutboxEffects(r.outbox, tx, effects); err != nil {
		return err
	}
	return tx.Commit()
}

// GetActiveByKind — активные дела по виду документа.
func (r *NomenclatureRepository) GetActiveByKind(kindCode string, year int) ([]models.Nomenclature, error) {
	rows, err := r.db.Query(`
		SELECT id, name, index, year, kind_codes, separator, numbering_mode, next_number, is_active
		FROM nomenclature
		WHERE $1 = ANY(kind_codes) AND year = $2 AND is_active = true
		ORDER BY index
	`, kindCode, year)
	if err != nil {
		return nil, fmt.Errorf("failed to get active nomenclature: %w", err)
	}
	defer rows.Close()

	items := make([]models.Nomenclature, 0)
	for rows.Next() {
		var item models.Nomenclature
		if err := rows.Scan(
			&item.ID, &item.Name, &item.Index, &item.Year,
			pq.Array(&item.KindCodes), &item.Separator, &item.NumberingMode, &item.NextNumber, &item.IsActive,
		); err != nil {
			return nil, err
		}

		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}
