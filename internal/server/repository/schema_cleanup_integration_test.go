package repository

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestPermissionSubjectsAndSystemPermissionKeyIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	userID := insertIntegrationUser(t, db, "schema-permissions")
	for _, subject := range []string{"user", "department"} {
		_, err := db.Exec(`INSERT INTO document_permissions (kind_code,subject_type,subject_key,action) VALUES ('incoming_letter',$1,$2,'register')`, subject, userID.String())
		require.NoError(t, err)
	}
	_, err := db.Exec(`INSERT INTO document_permissions (kind_code,subject_type,subject_key,action) VALUES ('incoming_letter','role','clerk','register')`)
	var pgErr *pq.Error
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, pq.ErrorCode("23514"), pgErr.Code)
	require.Equal(t, "document_permissions_subject_type_check", pgErr.Constraint)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id,permission) VALUES ($1,'admin')`, userID)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_system_permissions (user_id,permission) VALUES ($1,'admin')`, userID)
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, pq.ErrorCode("23505"), pgErr.Code)
	require.Equal(t, "user_system_permissions_pkey", pgErr.Constraint)
}

// Each removed prefix-only index has a remaining index for a minimal schema probe.
func TestAuditIndexesSupportCurrentQueriesIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec(`SET LOCAL enable_seqscan=off`)
	require.NoError(t, err)
	for _, item := range []struct {
		name, query, index string
		args               []any
	}{
		{"system permissions", `SELECT permission FROM user_system_permissions WHERE user_id=$1`, "user_system_permissions_pkey", []any{uuid.New()}},
		{"document kind and order", `SELECT id FROM documents WHERE kind=$1 ORDER BY created_at DESC LIMIT 20`, "idx_documents_kind_created_at", []any{"incoming_letter"}},
		{"ordered resolutions", `SELECT resolution FROM document_resolutions WHERE document_id=$1 ORDER BY position`, "idx_document_resolutions_document_position", []any{uuid.New()}},
		{"outgoing graph edges", `SELECT target_document_id FROM document_links WHERE source_document_id=$1`, "document_links_source_document_id_target_document_id_key", []any{uuid.New()}},
	} {
		t.Run(item.name, func(t *testing.T) {
			var raw []byte
			require.NoError(t, tx.QueryRow(`EXPLAIN (FORMAT JSON) `+item.query, item.args...).Scan(&raw))
			var plan []map[string]any
			require.NoError(t, json.Unmarshal(raw, &plan))
			indexes := []string{}
			var visit func(any)
			visit = func(value any) {
				switch node := value.(type) {
				case map[string]any:
					if name, ok := node["Index Name"].(string); ok {
						indexes = append(indexes, name)
					}
					for _, child := range node {
						visit(child)
					}
				case []any:
					for _, child := range node {
						visit(child)
					}
				}
			}
			visit(plan[0])
			require.Contains(t, indexes, item.index, string(raw))
		})
	}
}

func TestIncomingDocumentDeepPagePlanIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	owner := insertIntegrationUser(t, db, "incoming_plan")
	department, visible, hidden, outgoing := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	execSQL(t, db, `INSERT INTO departments(id,name) VALUES($1,'Plan department')`, department)
	execSQL(t, db, `UPDATE users SET department_id=$1 WHERE id=$2`, department, owner)
	execSQL(t, db, `INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES
		($1,'Visible','VIS',2026,ARRAY['incoming_letter']),
		($2,'Hidden','HID',2026,ARRAY['incoming_letter']),
		($3,'Outgoing','OUT',2026,ARRAY['outgoing_letter'])`, visible, hidden, outgoing)
	execSQL(t, db, `INSERT INTO department_nomenclature(department_id,nomenclature_id) VALUES($1,$2)`, department, visible)
	execSQL(t, db, `INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by,created_at)
		SELECT md5('incoming-plan-' || n)::uuid,
			CASE WHEN (n-1)%8 >= 6 THEN 'outgoing_letter' ELSE 'incoming_letter' END,
			CASE WHEN (n-1)%8 < 2 THEN $1::uuid WHEN (n-1)%8 < 6 THEN $2::uuid ELSE $3::uuid END,
			'PLAN-' || n, DATE '2026-01-01' + (n-1)/200, 'Письмо', 'Plan row', $4,
			TIMESTAMPTZ '2026-01-01 00:00:00+00' + (n-1)/2 * INTERVAL '1 minute'
		FROM generate_series(1,24000) AS seq(n)`, visible, hidden, outgoing, owner)
	execSQL(t, db, `INSERT INTO incoming_document_details(document_id,sender_signatory)
		SELECT id,NULL FROM documents WHERE kind='incoming_letter'`)
	recipient := uuid.New()
	execSQL(t, db, `INSERT INTO organizations(id,name) VALUES($1,'Plan recipient')`, recipient)
	execSQL(t, db, `INSERT INTO outgoing_document_details(document_id,sender_signatory,sender_executor,recipient_org_id,addressee)
		SELECT id,NULL,NULL,$1,NULL FROM documents WHERE kind='outgoing_letter'`, recipient)
	execSQL(t, db, `ANALYZE`)

	// The anchor is roughly 4,000 matching rows into the result and shares
	// its timestamp with the first row of the next page.
	var anchorID uuid.UUID
	var anchorTime time.Time
	require.NoError(t, db.QueryRow(`SELECT id,created_at FROM documents
		WHERE registration_number IN ('PLAN-8001','PLAN-8002') ORDER BY id DESC LIMIT 1`).Scan(&anchorID, &anchorTime))
	cursor, err := models.EncodeDocumentCursor(anchorTime, anchorID)
	require.NoError(t, err)
	filter := models.DocumentFilter{
		AccessScope:     &models.DocumentAccessScope{UserID: owner.String()},
		NomenclatureIDs: []string{visible.String(), hidden.String()},
		DateFrom:        "2026-01-15", DateTo: "2026-04-30", PageSize: 20, Cursor: cursor,
	}
	repo := NewIncomingDocumentRepository(database.Wrap(db))
	page, err := repo.GetList(filter)
	require.NoError(t, err)
	require.Len(t, page.Items, filter.PageSize)
	require.True(t, page.HasMore)
	require.True(t, anchorTime.Equal(page.Items[0].CreatedAt))
	require.NotEqual(t, anchorID, page.Items[0].ID)
	for _, doc := range page.Items {
		require.Equal(t, visible, doc.NomenclatureID)
	}

	query, args, err := incomingDocumentListQuery(filter)
	require.NoError(t, err)
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	explain := func(label string) {
		t.Helper()
		var raw []byte
		require.NoError(t, tx.QueryRow(`EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON, TIMING OFF) `+query, args...).Scan(&raw))
		var plan []struct {
			Plan struct {
				ActualRows float64 `json:"Actual Rows"`
			}
		}
		require.NoError(t, json.Unmarshal(raw, &plan))
		require.Len(t, plan, 1)
		require.Equal(t, float64(filter.PageSize+1), plan[0].Plan.ActualRows)
		t.Logf("%s: %s", label, raw)
	}
	explain("current schema")
	_, err = tx.Exec(`CREATE INDEX idx_documents_kind ON documents (kind)`)
	require.NoError(t, err)
	explain("with former kind index")
	_, err = tx.Exec(`DROP INDEX idx_documents_kind`)
	require.NoError(t, err)
	_, err = tx.Exec(`CREATE INDEX candidate_document_cursor ON documents (kind, created_at DESC, id DESC)`)
	require.NoError(t, err)
	explain("with stable cursor index")
}
