package repository

import (
	"testing"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
)

func TestWorkspaceRecentDocumentsIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	user, seed := seedIntegrationDocument(t, db)
	execSQL(t, db, `UPDATE documents SET created_at = '2026-09-01', updated_at = '2026-10-01' WHERE id = $1`, seed)
	incoming := uuid.MustParse("10000000-0000-0000-0000-000000000001")
	outgoing := uuid.MustParse("20000000-0000-0000-0000-000000000001")
	order := uuid.MustParse("30000000-0000-0000-0000-000000000001")
	appeal := uuid.MustParse("40000000-0000-0000-0000-000000000001")
	older := uuid.MustParse("50000000-0000-0000-0000-000000000001")
	nomenclatures := map[uuid.UUID]uuid.UUID{}
	insert := func(id uuid.UUID, kind, number, documentDate, registeredAt string) {
		nom := uuid.New()
		nomenclatures[id] = nom
		execSQL(t, db, `INSERT INTO nomenclature (id, name, index, year, kind_code, separator, numbering_mode)
            VALUES ($1, 'Recent ' || $2, $2, 2026, $3, '/', 'index_and_number')`, nom, number, kind)
		execSQL(t, db, `INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by, created_at, updated_at)
            VALUES ($1, $2, $3, $4, $5, 'Письмо', 'Content fallback', $6, $7, '2026-10-01')`,
			id, kind, nom, number, documentDate, user, registeredAt)
	}
	insert(incoming, "incoming_letter", "125", "2026-09-20", "2026-09-24T12:00:00Z")
	insert(outgoing, "outgoing_letter", "84", "2026-09-19", "2026-09-24T12:00:00Z")
	insert(order, "administrative_order", "41", "2026-09-22", "2026-09-23T12:00:00Z")
	insert(appeal, "citizen_appeal", "543", "2026-09-21", "2026-09-22T12:00:00Z")
	insert(older, "incoming_letter", "126", "2026-09-30", "2026-09-21T12:00:00Z")
	alpha, beta := insertOrganization(t, db, "Alpha"), insertOrganization(t, db, "Beta")
	execSQL(t, db, `INSERT INTO incoming_document_details (document_id, sender_signatory)
        VALUES ($1, NULL)`, incoming)
	execSQL(t, db, `INSERT INTO document_correspondent_registrations (document_id, registration_number, registration_date, correspondent_org_id, position)
        VALUES ($1, 'external-999', '2026-09-18', $2, 2), ($1, 'external-998', '2026-09-17', $3, 1)`, incoming, beta, alpha)
	execSQL(t, db, `INSERT INTO outgoing_document_details (document_id, sender_signatory, sender_executor, recipient_org_id, addressee)
        VALUES ($1, NULL,NULL,$2,NULL)`, outgoing, alpha)
	execSQL(t, db, `INSERT INTO administrative_order_details (document_id, title)
        VALUES ($1, 'О назначении')`, order)
	execSQL(t, db, `INSERT INTO citizen_appeal_details (document_id, appeal_date, applicant_full_name, registration_address, appeal_type, applicant_category)
        VALUES ($1, '2026-09-15', 'Петров А.В.', 'Address', 'заявление', 'Category')`, appeal)
	repo := NewWorkspaceRepository(database.Wrap(db))
	all := map[models.DocumentKind]models.DocumentAccessScope{}
	for _, spec := range models.AllDocumentKindSpecs() {
		all[spec.Code] = models.DocumentAccessScope{UserID: user.String()}
		execSQL(t, db, `INSERT INTO document_permissions(kind_code,subject_type,subject_key,action) VALUES($1,'user',$2,'register')`, spec.Code, user.String())
	}
	deskScopes := map[models.DocumentKind]models.DocumentAccessScope{models.DocumentKindIncomingLetter: {UserID: user.String()}}
	execSQL(t, db, `UPDATE documents SET created_at=CURRENT_TIMESTAMP WHERE id=$1`, incoming)
	history, err := repo.Registrations(deskScopes, user.String(), models.RegistrationDeskFilter{Page: 1, Search: "125"})
	require.NoError(t, err)
	require.Positive(t, history.Today)
	require.Equal(t, 1, history.Total)
	require.Equal(t, incoming.String(), history.Items[0].ID)
	pending := models.RegistrationDeskFilter{Page: 1, Pending: true, Search: "125"}
	queue, err := repo.Registrations(deskScopes, user.String(), pending)
	require.NoError(t, err)
	require.Zero(t, queue.Today)
	require.Equal(t, 1, queue.Total)
	pending.MineOnly = true
	queue, err = repo.Registrations(deskScopes, user.String(), pending)
	require.NoError(t, err)
	require.Equal(t, 1, queue.Total)
	require.Zero(t, queue.Today)
	execSQL(t, db, `INSERT INTO document_resolutions(document_id,resolution) VALUES ($1,'Исполнить')`, incoming)
	queue, err = repo.Registrations(deskScopes, user.String(), pending)
	require.NoError(t, err)
	require.Empty(t, queue.Items)
	require.Zero(t, queue.Total)
	execSQL(t, db, `UPDATE documents SET created_at='2026-09-24T12:00:00Z' WHERE id=$1`, incoming)
	items, err := repo.RecentDocuments(all)
	require.NoError(t, err)
	require.Len(t, items, 4)
	ids := func(items []models.WorkspaceDocument) []uuid.UUID {
		result := []uuid.UUID{}
		for _, item := range items {
			result = append(result, item.ID)
		}
		return result
	}
	require.Equal(t, []uuid.UUID{outgoing, incoming, order, appeal}, ids(items))
	require.Equal(t, "125", items[1].DocumentNumber)
	require.Equal(t, "2026-09-20", items[1].DocumentDate.Format("2006-01-02"))
	require.Equal(t, "2026-09-24", items[1].RegisteredAt.Format("2006-01-02"))
	require.Equal(t, []string{"Alpha", "Beta"}, items[1].Correspondents)
	require.Equal(t, "Alpha", items[1].Description)
	require.Equal(t, "Alpha", items[0].Description)
	require.Equal(t, "О назначении", items[2].Description)
	require.Equal(t, "Петров А.В.", items[3].Description)
	// Department, co-executor and full link-chain roots combine before LIMIT.
	other := insertIntegrationUser(t, db, "recent-other")
	department := uuid.New()
	execSQL(t, db, `INSERT INTO departments(id,name) VALUES($1,'Recent department')`, department)
	execSQL(t, db, `UPDATE users SET department_id=$1 WHERE id=$2`, department, other)
	for _, doc := range []uuid.UUID{incoming, outgoing} {
		execSQL(t, db, `INSERT INTO department_nomenclature(department_id,nomenclature_id) VALUES($1,$2)`, department, nomenclatures[doc])
	}
	execSQL(t, db, `INSERT INTO document_deadline_controls(id,document_id,executor_id,co_executor_ids,subject,due_date,created_by) VALUES($4,$1,$2,ARRAY[$3]::uuid[],'Read edge','2026-10-10',$2)`, order, user, other, uuid.New())
	execSQL(t, db, `INSERT INTO document_links(source_document_id,target_document_id,link_type,created_by) VALUES($1,$2,'related',$3)`, order, appeal, user)
	unrelated := uuid.New()
	insert(unrelated, "outgoing_letter", "85", "2026-09-25", "2026-09-25T12:00:00Z")
	scopes := map[models.DocumentKind]models.DocumentAccessScope{}
	for _, spec := range models.AllDocumentKindSpecs() {
		scopes[spec.Code] = models.DocumentAccessScope{UserID: other.String()}
	}
	items, err = repo.RecentDocuments(scopes)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{outgoing, incoming, order, appeal}, ids(items))
	require.NotContains(t, ids(items), unrelated)
	// Combined roots and links never duplicate the bounded preview.
	require.Len(t, items, 4)
	items, err = repo.RecentDocuments(map[models.DocumentKind]models.DocumentAccessScope{models.DocumentKindOutgoingLetter: {}})
	require.NoError(t, err)
	require.Empty(t, items)
	items, err = repo.RecentDocuments(map[models.DocumentKind]models.DocumentAccessScope{models.DocumentKindIncomingLetter: {UserID: user.String()}})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{incoming, older}, ids(items))
	require.Equal(t, "Content fallback", items[1].Description)
	require.Empty(t, items[1].Correspondents)
	// An executor without registration permissions or department roots still sees
	// their control's document and its linked documents.
	terminal := uuid.New()
	insert(terminal, "outgoing_letter", "86", "2026-09-18", "2026-09-20T12:00:00Z")
	execSQL(t, db, `INSERT INTO document_links(source_document_id,target_document_id,link_type,created_by) VALUES($1,$2,'related',$3)`, appeal, terminal, user)
	execSQL(t, db, `DELETE FROM department_nomenclature WHERE department_id=$1`, department)
	items, err = repo.RecentDocuments(scopes)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{order, appeal, terminal}, ids(items))
	execSQL(t, db, `DELETE FROM document_links WHERE source_document_id=$1 AND target_document_id=$2`, appeal, terminal)
	items, err = repo.RecentDocuments(scopes)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{order, appeal}, ids(items))
	execSQL(t, db, `UPDATE document_deadline_controls SET executor_id=$1, co_executor_ids='{}', status='completed', executed_on='2026-10-10', completed_at=now(), completed_by=$1 WHERE document_id=$2`, other, order)
	items, err = repo.RecentDocuments(scopes)
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{order, appeal}, ids(items))
	execSQL(t, db, `UPDATE document_deadline_controls SET status='cancelled', executed_on=NULL, completed_at=NULL, completed_by=NULL, cancellation_reason='Отменён' WHERE document_id=$1`, order)
	items, err = repo.RecentDocuments(scopes)
	require.NoError(t, err)
	require.Empty(t, items)

	// Grouping visibility by principal must not lend one scope's permissions to
	// another principal or include kinds absent from the requested scopes.
	items, err = repo.RecentDocuments(map[models.DocumentKind]models.DocumentAccessScope{
		models.DocumentKindIncomingLetter: {UserID: user.String()},
		models.DocumentKindOutgoingLetter: {UserID: other.String()},
	})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{incoming, older}, ids(items))
	items, err = repo.RecentDocuments(nil)
	require.NoError(t, err)
	require.Empty(t, items)

}
