package repository

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
)

func TestGraphCardReadersLoadOnlyUsedAssociationsIntegration(t *testing.T) {
	sqlDB := integrationdb.Open(t)
	userID := insertIntegrationUser(t, sqlDB, "graph_card_reader")
	db := database.Wrap(sqlDB)
	ids := map[models.DocumentKind]uuid.UUID{}
	for _, item := range []struct {
		kind    models.DocumentKind
		index   string
		docType string
	}{
		{models.DocumentKindIncomingLetter, "GI", "Письмо"},
		{models.DocumentKindOutgoingLetter, "GX", "Договор"},
		{models.DocumentKindCitizenAppeal, "GC", "Обращение"},
		{models.DocumentKindAdministrativeOrder, "GO", "Приказ"},
	} {
		nomID, docID := uuid.New(), uuid.New()
		ids[item.kind] = docID
		execSQL(t, sqlDB, `INSERT INTO nomenclature (id, name, index, year, kind_code) VALUES ($1, 'Graph card', $2, 2026, $3)`, nomID, item.index, item.kind)
		execSQL(t, sqlDB, `INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by) VALUES ($1, $2, $3, $4, '2026-09-01', $5, 'Graph content', $6)`, docID, item.kind, nomID, item.index+"/1", item.docType, userID)
	}
	incomingID := ids[models.DocumentKindIncomingLetter]
	outgoingID := ids[models.DocumentKindOutgoingLetter]
	appealID := ids[models.DocumentKindCitizenAppeal]
	orderID := ids[models.DocumentKindAdministrativeOrder]
	execSQL(t, sqlDB, `INSERT INTO incoming_document_details (document_id, sender_signatory) VALUES ($1, 'Signer')`, incomingID)
	execSQL(t, sqlDB, `INSERT INTO citizen_appeal_details (document_id, appeal_date, applicant_full_name, registration_address, appeal_type, applicant_category) VALUES ($1, '2026-09-01', 'Applicant', 'Address', 'заявление', 'person')`, appealID)
	execSQL(t, sqlDB, `INSERT INTO administrative_order_details (document_id, title, execution_controller) VALUES ($1, 'Order title', 'Controller')`, orderID)
	orgID := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO organizations (id, name) VALUES ($1, 'First correspondent')`, orgID)
	execSQL(t, sqlDB, `INSERT INTO outgoing_document_details (document_id, recipient_org_id, sender_signatory, sender_executor, addressee) VALUES ($1, $2, 'Signer', 'Executor', 'Addressee')`, outgoingID, orgID)
	for _, docID := range []uuid.UUID{incomingID, appealID} {
		execSQL(t, sqlDB, `INSERT INTO document_correspondent_registrations (document_id, registration_number, registration_date, correspondent_org_id) VALUES ($1, 'CORR/1', '2026-09-01', $2)`, docID, orgID)
		execSQL(t, sqlDB, `INSERT INTO document_resolutions (document_id, resolution) VALUES ($1, 'Unused resolution')`, docID)
	}
	execSQL(t, sqlDB, `INSERT INTO document_resolutions (document_id, resolution, position) VALUES ($1, 'Later resolution', 2)`, incomingID)
	secondOrgID := uuid.New()
	execSQL(t, sqlDB, `INSERT INTO organizations (id, name) VALUES ($1, 'Second correspondent')`, secondOrgID)
	execSQL(t, sqlDB, `INSERT INTO document_correspondent_registrations (document_id, registration_number, registration_date, correspondent_org_id, position) VALUES ($1, 'CORR/2', '2026-09-01', $2, 2)`, incomingID, secondOrgID)
	execSQL(t, sqlDB, `INSERT INTO administrative_order_acknowledgment_people (document_id, full_name) VALUES ($1, 'Unused person')`, orderID)

	secondIncomingID, excludedIncomingID := uuid.New(), uuid.New()
	for i, id := range []uuid.UUID{secondIncomingID, excludedIncomingID} {
		number := []string{"GI/2", "GI/3"}[i]
		execSQL(t, sqlDB, `INSERT INTO documents (id, kind, nomenclature_id, registration_number, registration_date, document_type, content, created_by)
			SELECT $1, kind, nomenclature_id, $2, registration_date, document_type, content, created_by FROM documents WHERE id = $3`, id, number, incomingID)
		execSQL(t, sqlDB, `INSERT INTO incoming_document_details (document_id, sender_signatory) VALUES ($1, 'Signer')`, id)
		execSQL(t, sqlDB, `INSERT INTO document_correspondent_registrations (document_id, registration_number, registration_date, correspondent_org_id)
			VALUES ($1, $2, '2026-09-01', $3)`, id, number, secondOrgID)
	}

	incoming, err := NewIncomingDocumentRepository(db).GetByIDs([]uuid.UUID{secondIncomingID, incomingID})
	require.NoError(t, err)
	require.Len(t, incoming, 2)
	type cardAssociation struct {
		documentNumber    string
		correspondentName string
	}
	actual := make(map[uuid.UUID]cardAssociation)
	for _, card := range incoming {
		require.Len(t, card.Correspondents, 1)
		require.Nil(t, card.Resolution)
		correspondent := card.Correspondents[0]
		actual[card.ID] = cardAssociation{card.IncomingNumber, correspondent.CorrespondentName}
	}
	require.Equal(t, map[uuid.UUID]cardAssociation{
		incomingID:       {"GI/1", "First correspondent"},
		secondIncomingID: {"GI/2", "Second correspondent"},
	}, actual)
	fullIncoming, err := NewIncomingDocumentRepository(db).GetByID(incomingID)
	require.NoError(t, err)
	require.Len(t, fullIncoming.Correspondents, 2, "the full card must retain all correspondents")
	require.Equal(t, "First correspondent", fullIncoming.Correspondents[0].CorrespondentName)
	require.Equal(t, "Second correspondent", fullIncoming.Correspondents[1].CorrespondentName)
	require.NotNil(t, fullIncoming.Resolution)
	require.Equal(t, "Unused resolution", *fullIncoming.Resolution)
	firstResolutions, err := loadFirstDocumentResolutionsByDocumentIDs(db, []uuid.UUID{incomingID})
	require.NoError(t, err)
	require.NotNil(t, firstResolutions[incomingID])
	require.Equal(t, fullIncoming.Resolution, firstResolutions[incomingID].Resolution, "card and list must select the same first resolution")

	outgoing, err := NewOutgoingDocumentRepository(db).GetByIDs([]uuid.UUID{outgoingID})
	require.NoError(t, err)
	require.Len(t, outgoing, 1)
	require.Equal(t, "GX/1", outgoing[0].OutgoingNumber)
	require.Equal(t, "Graph content", outgoing[0].Content)
	require.Equal(t, "First correspondent", outgoing[0].RecipientOrgName)

	appeals, err := NewCitizenAppealRepository(db).GetByIDs([]uuid.UUID{appealID})
	require.NoError(t, err)
	require.Len(t, appeals, 1)
	require.Equal(t, "Applicant", appeals[0].ApplicantFullName)
	require.Empty(t, appeals[0].Correspondents)
	require.Empty(t, appeals[0].Resolutions)

	orders, err := NewAdministrativeOrderRepository(db).GetByIDs([]uuid.UUID{orderID})
	require.NoError(t, err)
	require.Len(t, orders, 1)
	require.Equal(t, "GO/1", orders[0].OrderNumber)
	require.Equal(t, "Controller", orders[0].ExecutionController)
	require.Empty(t, orders[0].AcknowledgmentPeople)
}
