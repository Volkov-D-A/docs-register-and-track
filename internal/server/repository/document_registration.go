package repository

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/lib/pq"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/effects"
)

const (
	numberingModeIndexAndNumber = "index_and_number"
	numberingModeNumberOnly     = "number_only"
	numberingModeManualOnly     = "manual_only"
)

func lockRegistrationCaseTx(tx *sql.Tx, kind models.DocumentKind, nomenclatureID uuid.UUID) (*models.Nomenclature, error) {
	var item models.Nomenclature

	if err := tx.QueryRow(`
		SELECT index, separator, numbering_mode, next_number, kind_codes, is_active
		FROM nomenclature
		WHERE id = $1
		FOR UPDATE
	`, nomenclatureID).Scan(&item.Index, &item.Separator, &item.NumberingMode, &item.NextNumber, pq.Array(&item.KindCodes), &item.IsActive); err != nil {
		if err == sql.ErrNoRows {
			return nil, models.NewNotFound("номенклатура не найдена")
		}
		return nil, fmt.Errorf("failed to lock nomenclature: %w", err)
	}

	if !slices.Contains(item.KindCodes, string(kind)) {
		return nil, models.NewBadRequest("выберите номенклатуру для нужного вида документа")
	}
	if !item.IsActive {
		return nil, models.NewBadRequest("выберите действующее дело номенклатуры")
	}

	return &item, nil
}

func resolveRegistrationNumberTx(tx *sql.Tx, kind models.DocumentKind, nomenclatureID uuid.UUID, requestedNumber string) (string, error) {
	item, err := lockRegistrationCaseTx(tx, kind, nomenclatureID)
	if err != nil {
		return "", err
	}
	index, separator, numberingMode, nextNumber := item.Index, item.Separator, item.NumberingMode, item.NextNumber
	number := strings.TrimSpace(requestedNumber)
	if numberingMode == numberingModeManualOnly {
		if number == "" {
			return "", models.NewBadRequest("укажите регистрационный номер вручную")
		}
		return number, nil
	}

	number = formatDocumentNumber(index, separator, numberingMode, nextNumber)
	if _, err := tx.Exec(`
		UPDATE nomenclature
		SET next_number = next_number + 1
		WHERE id = $1
	`, nomenclatureID); err != nil {
		return "", fmt.Errorf("failed to increment nomenclature number: %w", err)
	}

	return number, nil
}

func resolveAdminRegistrationNumberTx(tx *sql.Tx, outbox *OutboxRepository, actorID uuid.UUID, kind models.DocumentKind, nomenclatureID uuid.UUID, override models.AdminNumberOverride) (string, error) {
	item, err := lockRegistrationCaseTx(tx, kind, nomenclatureID)
	if err != nil {
		return "", err
	}
	index, separator, numberingMode, nextNumber := item.Index, item.Separator, item.NumberingMode, item.NextNumber
	if override.Number < 1 {
		return "", models.NewBadRequest("укажите номер документа больше 0")
	}

	switch override.Mode {
	case models.AdminNumberModeInsertShift:
		if numberingMode == numberingModeManualOnly {
			return "", models.NewBadRequest("в деле с ручной нумерацией нельзя сдвигать номера")
		}
		if strings.TrimSpace(override.Suffix) != "" {
			return "", models.NewBadRequest("для вставки со сдвигом укажите номер без литеры")
		}
		if err := shiftRegistrationNumbersTx(tx, outbox, actorID, nomenclatureID, item, override.Number); err != nil {
			return "", err
		}
		if override.Number >= nextNumber {
			nextNumber = override.Number + 1
		} else {
			nextNumber++
		}
		if _, err := tx.Exec(`
			UPDATE nomenclature
			SET next_number = $2
			WHERE id = $1
		`, nomenclatureID, nextNumber); err != nil {
			return "", fmt.Errorf("failed to update nomenclature number after admin insert: %w", err)
		}
	case models.AdminNumberModeLiteral:
		// Литерный номер не меняет счетчик и существующие документы.
	default:
		return "", models.NewBadRequest("неверный режим административной нумерации")
	}

	number := formatDocumentNumberWithSuffix(index, separator, numberingMode, override.Number, strings.TrimSpace(override.Suffix))
	return number, nil
}

func formatDocumentNumber(index, separator, numberingMode string, number int) string {
	switch numberingMode {
	case numberingModeManualOnly:
		return ""
	case numberingModeNumberOnly:
		return fmt.Sprintf("%d", number)
	default:
		sep := separator
		if sep == "" {
			sep = "-"
		}
		return fmt.Sprintf("%s%s%d", index, sep, number)
	}
}

func formatDocumentNumberWithSuffix(index, separator, numberingMode string, number int, suffix string) string {
	switch numberingMode {
	case numberingModeManualOnly, numberingModeNumberOnly:
		return fmt.Sprintf("%d%s", number, suffix)
	default:
		sep := separator
		if sep == "" {
			sep = "-"
		}
		return fmt.Sprintf("%s%s%d%s", index, sep, number, suffix)
	}
}

func shiftRegistrationNumbersTx(tx *sql.Tx, outbox *OutboxRepository, actorID, nomenclatureID uuid.UUID, item *models.Nomenclature, startNumber int) error {
	if outbox == nil {
		return ErrOutboxNotConfigured
	}
	// The case lock serializes shifts. Only numeric order avoids transient collisions.
	rows, err := tx.Query(`
		SELECT id, registration_number
		FROM documents
		WHERE nomenclature_id = $1
		FOR UPDATE
	`, nomenclatureID)
	if err != nil {
		return fmt.Errorf("failed to lock documents for number shift: %w", err)
	}
	defer rows.Close()

	type numberedDocument struct {
		id       uuid.UUID
		number   int
		original string
	}
	docs := make([]numberedDocument, 0)
	for rows.Next() {
		var id uuid.UUID
		var registrationNumber string
		if err := rows.Scan(&id, &registrationNumber); err != nil {
			return fmt.Errorf("failed to scan document for number shift: %w", err)
		}
		number, ok := parseFormattedDocumentNumber(item.Index, item.Separator, item.NumberingMode, registrationNumber)
		if ok && number >= startNumber {
			docs = append(docs, numberedDocument{id: id, number: number, original: registrationNumber})
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("number shift rows error: %w", err)
	}

	sort.Slice(docs, func(i, j int) bool {
		return docs[i].number > docs[j].number
	})
	for _, doc := range docs {
		newNumber := formatDocumentNumber(item.Index, item.Separator, item.NumberingMode, doc.number+1)
		var version int64
		if err := tx.QueryRow(`UPDATE documents
            SET registration_number = $1, updated_at = CURRENT_TIMESTAMP, edit_version = edit_version + 1
            WHERE id = $2 RETURNING edit_version`, newNumber, doc.id).Scan(&version); err != nil {
			return fmt.Errorf("failed to shift document registration number: %w", err)
		}
		event, err := effects.NewJournalOutboxEvent(fmt.Sprintf("document:%s:shift:%d", doc.id, version), models.CreateJournalEntryRequest{
			DocumentID: doc.id, UserID: actorID, Action: "REGISTRATION_NUMBER_SHIFT",
			Details: fmt.Sprintf("Регистрационный номер изменён с «%s» на «%s» при административной вставке", doc.original, newNumber),
		})
		if err != nil {
			return err
		}
		if err := outbox.EnqueueTx(tx, event); err != nil {
			return err
		}
	}
	return nil
}

func parseFormattedDocumentNumber(index, separator, numberingMode, registrationNumber string) (int, bool) {
	value := strings.TrimSpace(registrationNumber)
	switch numberingMode {
	case numberingModeNumberOnly:
		number, err := strconv.Atoi(value)
		return number, err == nil
	default:
		sep := separator
		if sep == "" {
			sep = "-"
		}
		prefix := index + sep
		if !strings.HasPrefix(value, prefix) {
			return 0, false
		}
		number, err := strconv.Atoi(strings.TrimPrefix(value, prefix))
		return number, err == nil
	}
}

func isUniqueViolation(err error, constraint string) bool {
	var pqErr *pq.Error
	if err == nil || !errors.As(err, &pqErr) {
		return false
	}
	if pqErr.Code != "23505" {
		return false
	}
	return constraint == "" || pqErr.Constraint == constraint
}
