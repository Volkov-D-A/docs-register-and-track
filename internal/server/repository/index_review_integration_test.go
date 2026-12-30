package repository

import (
	"encoding/json"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestSearchOutboxAndJournalIndexPlansIntegration(t *testing.T) {
	if os.Getenv("DOCFLOW_INTEGRATION_INDEX_REVIEW") != "1" {
		t.Skip("set DOCFLOW_INTEGRATION_INDEX_REVIEW=1 to run the larger query-plan fixture")
	}
	db := integrationdb.Open(t)
	owner := insertIntegrationUser(t, db, "index-review")
	department, unusedDepartment, mainNom, unusedNom := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	execSQL(t, db, `INSERT INTO departments(id,name) VALUES($1,'Index review'),($2,'Unused')`, department, unusedDepartment)
	execSQL(t, db, `INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES
		($1,'Main','INDEX',2026,ARRAY['incoming_letter']),($2,'Unused','UNUSED',2026,ARRAY['incoming_letter'])`, mainNom, unusedNom)
	execSQL(t, db, `UPDATE users SET department_id=$1 WHERE id=$2`, department, owner)
	execSQL(t, db, `INSERT INTO department_nomenclature(department_id,nomenclature_id) VALUES($1,$2)`, department, mainNom)
	execSQL(t, db, `INSERT INTO nomenclature(id,name,index,year,kind_codes)
		SELECT md5('nom-'||n)::uuid,'Review '||n,'N-'||n,2026,ARRAY['incoming_letter'] FROM generate_series(1,12000) n`)
	execSQL(t, db, `INSERT INTO department_nomenclature(department_id,nomenclature_id)
		SELECT $1,md5('nom-'||n)::uuid FROM generate_series(1,12000) n`, department)
	execSQL(t, db, `INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic,department_id)
		SELECT md5('user-'||n)::uuid,'index-user-'||n,'hash','Test','Worker',true,$1 FROM generate_series(1,12000) n`, department)
	execSQL(t, db, `INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by)
		SELECT md5('doc-'||n)::uuid,'incoming_letter',$1,'IDX-'||n,'2026-10-01','Письмо',
			CASE WHEN n%30=0 THEN 'ремонт водопровода' ELSE 'ремонт дороги' END,$2
		FROM generate_series(1,12000) n`, mainNom, owner)
	execSQL(t, db, `INSERT INTO incoming_document_details(document_id,sender_signatory)
		SELECT id,NULL FROM documents`)
	execSQL(t, db, `INSERT INTO document_journal(document_id,user_id,action,details,created_at)
		SELECT md5('doc-'||CASE WHEN n<=2000 THEN 1 ELSE (n-1)%12000+1 END)::uuid,
			md5('user-'||((n-1)%12000+1))::uuid,'INDEX','sample',
			TIMESTAMPTZ '2026-10-01 00:00:00Z' + n * INTERVAL '1 second' FROM generate_series(1,36000) n`)
	execSQL(t, db, `INSERT INTO document_command_idempotency(principal_id,operation,idempotency_key,request_hash,document_id)
		SELECT $1,'create',md5('command-'||n)::uuid,'hash',md5('doc-'||n)::uuid FROM generate_series(1,12000) n`, owner)
	execSQL(t, db, `INSERT INTO event_outbox(event_type,deduplication_key,payload,available_at,created_at,processed_at,failed_at,processing_started_at)
		SELECT 'journal_entry','index-'||n,'{}',now()-INTERVAL '1 hour',now() - (48001-n) * INTERVAL '1 second',
			CASE WHEN n<=12000 THEN now() END,
			CASE WHEN n BETWEEN 12001 AND 30000 THEN now() END,
			CASE WHEN n BETWEEN 30001 AND 47000 THEN now() END
		FROM generate_series(1,48000) n`)
	org := insertOrganization(t, db, "Тестовая организация")
	execSQL(t, db, `INSERT INTO document_resolutions(document_id,resolution)
        SELECT id,'Согласовать до пятницы' FROM documents`)
	execSQL(t, db, `INSERT INTO document_correspondent_registrations(document_id,registration_number,registration_date,correspondent_org_id)
        SELECT id,registration_number,registration_date,$1 FROM documents`, org)
	execSQL(t, db, `ANALYZE`)

	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	// Compare with the pre-010 plan. The enclosing transaction restores the index.
	_, err = tx.Exec("DROP INDEX idx_event_outbox_claim")
	require.NoError(t, err)
	explain := func(name, query string, args ...any) {
		t.Helper()
		// In particular, EXPLAIN ANALYZE on the claim UPDATE must not change
		// the eligible rows for the comparison.
		_, err := tx.Exec("SAVEPOINT plan_probe")
		require.NoError(t, err)
		var raw []byte
		require.NoError(t, tx.QueryRow("EXPLAIN (ANALYZE, BUFFERS, FORMAT JSON, TIMING OFF) "+query, args...).Scan(&raw))
		_, err = tx.Exec("ROLLBACK TO SAVEPOINT plan_probe")
		require.NoError(t, err)
		_, err = tx.Exec("RELEASE SAVEPOINT plan_probe")
		require.NoError(t, err)
		var compact json.RawMessage
		require.NoError(t, json.Unmarshal(raw, &compact))
		out, err := json.Marshal(compact)
		require.NoError(t, err)
		t.Logf("%s: %s", name, out)
	}
	scopes := map[models.DocumentKind]models.DocumentAccessScope{models.DocumentKindIncomingLetter: {UserID: owner.String()}}
	_, err = tx.Exec("SAVEPOINT search_fixture")
	require.NoError(t, err)
	_, err = tx.Exec("SET LOCAL jit = off")
	require.NoError(t, err)
	for _, visibility := range []string{"wide", "narrow"} {
		if visibility == "narrow" {
			_, err = tx.Exec(`UPDATE documents SET nomenclature_id=$1 WHERE registration_number NOT IN ('IDX-1','IDX-30')`, unusedNom)
			require.NoError(t, err)
		}
		for _, item := range []struct{ name, query string }{{"common", "ремонт"}, {"selective", "водопровод"}} {
			query, args := documentSearchQuery(dto.DocumentSearchRequest{Query: item.query, Page: 1, PageSize: 50}, scopes)
			explain("full text "+visibility+" "+item.name, query, args...)
		}
	}
	_, err = tx.Exec("ROLLBACK TO SAVEPOINT search_fixture")
	require.NoError(t, err)
	var busyDocument uuid.UUID
	require.NoError(t, tx.QueryRow("SELECT md5('doc-1')::uuid").Scan(&busyDocument))
	probes := []struct {
		name, query, candidate string
		arg                    any
	}{
		{"outbox claim", claimOutboxQuery, "CREATE INDEX candidate_claim ON event_outbox(created_at) WHERE processed_at IS NULL AND failed_at IS NULL AND processing_started_at IS NULL", 50},
		{"journal by document", journalByDocumentQuery, "CREATE INDEX candidate_journal ON document_journal(document_id,created_at DESC)", busyDocument},
		{"fk nomenclature", "SELECT 1 FROM department_nomenclature WHERE nomenclature_id=$1 FOR KEY SHARE", "CREATE INDEX candidate_nomenclature ON department_nomenclature(nomenclature_id)", unusedNom},
		{"fk department", "SELECT 1 FROM users WHERE department_id=$1 FOR KEY SHARE", "CREATE INDEX candidate_department ON users(department_id)", unusedDepartment},
		{"fk idempotency document", "SELECT 1 FROM document_command_idempotency WHERE document_id=$1 FOR KEY SHARE", "CREATE INDEX candidate_idempotency ON document_command_idempotency(document_id)", busyDocument},
		{"fk journal user", "SELECT 1 FROM document_journal WHERE user_id=$1 FOR KEY SHARE", "CREATE INDEX candidate_journal_actor ON document_journal(user_id)", owner},
	}
	for _, probe := range probes {
		explain(probe.name+" before", probe.query, probe.arg)
	}
	for _, probe := range probes {
		_, err := tx.Exec(probe.candidate)
		require.NoError(t, err)
	}
	for _, probe := range probes {
		explain(probe.name+" after", probe.query, probe.arg)
	}
}
