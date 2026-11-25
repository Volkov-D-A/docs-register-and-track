package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestJournalAndAuditOutboxInsertsAreIdempotentIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	db := database.Wrap(sqlDB)
	userID, documentID := seedIntegrationDocument(t, sqlDB)
	journal := NewJournalRepository(db)
	audit := NewAdminAuditLogRepository(db)
	journalRequest := models.CreateJournalEntryRequest{DocumentID: documentID, UserID: userID, Action: "JOURNAL_TEST", Details: "journal details"}
	auditRequest := models.CreateAdminAuditLogRequest{UserID: userID, UserName: "Tester", Action: "AUDIT_TEST", Details: "audit details"}

	for range 2 {
		require.NoError(t, journal.CreateFromOutbox(context.Background(), journalRequest, "journal:integration:retry"))
		require.NoError(t, audit.CreateFromOutbox(context.Background(), auditRequest, "audit:integration:retry"))
	}
	var journalCount, auditCount int
	require.NoError(t, sqlDB.QueryRow(`SELECT COUNT(*) FROM document_journal WHERE outbox_deduplication_key = $1`, "journal:integration:retry").Scan(&journalCount))
	require.NoError(t, sqlDB.QueryRow(`SELECT COUNT(*) FROM admin_audit_log WHERE outbox_deduplication_key = $1`, "audit:integration:retry").Scan(&auditCount))
	require.Equal(t, 1, journalCount)
	require.Equal(t, 1, auditCount)

	var savedJournal models.CreateJournalEntryRequest
	require.NoError(t, sqlDB.QueryRow(`SELECT document_id, user_id, action, details FROM document_journal WHERE outbox_deduplication_key=$1`, "journal:integration:retry").
		Scan(&savedJournal.DocumentID, &savedJournal.UserID, &savedJournal.Action, &savedJournal.Details))
	require.Equal(t, journalRequest, savedJournal)
	var savedAudit models.CreateAdminAuditLogRequest
	require.NoError(t, sqlDB.QueryRow(`SELECT user_id, user_name, action, details FROM admin_audit_log WHERE outbox_deduplication_key=$1`, "audit:integration:retry").
		Scan(&savedAudit.UserID, &savedAudit.UserName, &savedAudit.Action, &savedAudit.Details))
	require.Equal(t, auditRequest, savedAudit)

	checkForeignKey := func(err error, constraint string) {
		t.Helper()
		var pgErr *pq.Error
		require.ErrorAs(t, err, &pgErr)
		require.Equal(t, pq.ErrorCode("23503"), pgErr.Code)
		require.Equal(t, constraint, pgErr.Constraint)
	}
	badJournal := journalRequest
	badJournal.DocumentID = uuid.New()
	checkForeignKey(journal.CreateFromOutbox(context.Background(), badJournal, "journal:integration:invalid"), "document_journal_document_id_fkey")
	badAudit := auditRequest
	badAudit.UserID = uuid.New()
	checkForeignKey(audit.CreateFromOutbox(context.Background(), badAudit, "audit:integration:invalid"), "admin_audit_log_user_id_fkey")

	require.NoError(t, sqlDB.QueryRow(`SELECT COUNT(*) FROM document_journal WHERE outbox_deduplication_key=$1`, "journal:integration:invalid").Scan(&journalCount))
	require.NoError(t, sqlDB.QueryRow(`SELECT COUNT(*) FROM admin_audit_log WHERE outbox_deduplication_key=$1`, "audit:integration:invalid").Scan(&auditCount))
	require.Zero(t, journalCount)
	require.Zero(t, auditCount)
}
