package repository

import (
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/database"
	"github.com/Volkov-D-A/docs-register-and-track/internal/server/testutil/integrationdb"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"testing"
	"time"
)

func TestDocumentPeopleRenameAndOrganizationScopeIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	repo := NewReferenceRepository(database.Wrap(db))
	user, org, otherOrg, nom, doc := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	execSQL(t, db, `INSERT INTO users(id,login,password_hash,last_name,first_name,no_patronymic) VALUES($1,'user','hash','Иванов','Иван',TRUE)`, user)
	execSQL(t, db, `INSERT INTO organizations(id,name) VALUES($1,'Первая'),($2,'Вторая')`, org, otherOrg)
	execSQL(t, db, `INSERT INTO nomenclature(id,name,index,year,kind_codes,numbering_mode) VALUES($1,'Дело','','2026',ARRAY['outgoing_letter'],'number_only')`, nom)
	execSQL(t, db, `INSERT INTO nomenclature(name,index,year,kind_codes,numbering_mode) VALUES('Другое','','2026',ARRAY['outgoing_letter'],'manual_only')`)
	execSQL(t, db, `INSERT INTO documents(id,kind,nomenclature_id,registration_number,registration_date,document_type,content,created_by) VALUES($1,'outgoing_letter',$2,'1','2026-01-01','Письмо','Текст',$3)`, doc, nom, user)
	require.NoError(t, repo.SaveDocumentPerson("authors", uuid.Nil, "Автор", nil))
	authors, err := repo.ListDocumentPeople("authors", "")
	require.NoError(t, err)
	require.Len(t, authors, 1)
	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	for _, id := range []uuid.UUID{org, org, otherOrg} {
		require.NoError(t, saveOrganizationContact(tx, id, "Петров"))
	}
	require.NoError(t, tx.Commit())
	execSQL(t, db, `INSERT INTO outgoing_document_details(document_id,sender_signatory,recipient_org_id,addressee) VALUES($1,'Автор',$2,'Петров')`, doc, org)
	execSQL(t, db, `INSERT INTO document_resolutions(document_id,resolution_author) VALUES($1,'Автор')`, doc)
	people, err := repo.ListDocumentPeople("contacts", "Первая")
	require.NoError(t, err)
	require.Len(t, people, 1)
	require.NoError(t, repo.SaveDocumentPerson("contacts", uuid.MustParse(people[0].ID), "Петрова", nil))
	require.NoError(t, repo.SaveDocumentPerson("authors", uuid.MustParse(authors[0].ID), "Новый автор", nil))
	card, err := NewOutgoingDocumentRepository(database.Wrap(db)).GetByID(doc)
	require.NoError(t, err)
	require.Equal(t, "Петрова", card.Addressee)
	require.Equal(t, "Новый автор", card.SenderSignatory)
	var author string
	require.NoError(t, db.QueryRow("SELECT resolution_author FROM document_resolutions WHERE document_id=$1", doc).Scan(&author))
	require.Equal(t, "Новый автор", author)
	require.Error(t, repo.DeleteDocumentPerson("authors", uuid.MustParse(authors[0].ID), nil))
	require.Error(t, repo.DeleteDocumentPerson("contacts", uuid.MustParse(people[0].ID), nil))
	other, err := repo.ListDocumentPeople("contacts", "Вторая")
	require.NoError(t, err)
	require.Len(t, other, 1)
	require.Equal(t, "Петров", other[0].Name)
}

func TestIncomingSignatoryOrganizationIntegration(t *testing.T) {
	db := integrationdb.Open(t)
	wrapped := database.Wrap(db)
	repo := NewIncomingDocumentRepository(wrapped)
	repo.SetOutbox(NewOutboxRepository(wrapped))
	user := insertIntegrationUser(t, db, "registrar")
	nom := uuid.New()
	execSQL(t, db, `INSERT INTO nomenclature(id,name,index,year,kind_codes) VALUES($1,'Документы','ВХ',2026,ARRAY['incoming_letter'])`, nom)
	date := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	first := models.DocumentCorrespondentRegistration{RegistrationNumber: "1", RegistrationDate: date, CorrespondentName: "Первая"}
	second := models.DocumentCorrespondentRegistration{RegistrationNumber: "2", RegistrationDate: date, CorrespondentName: "Вторая"}
	register := func(senders []models.DocumentCorrespondentRegistration, selected string) (*models.IncomingDocument, error) {
		return repo.CreateWithJournal(models.CreateIncomingDocRequest{
			IncomingDate: date, NomenclatureID: nom, DocumentTypeID: models.DocumentTypeLetter, CreatedBy: user,
			IdempotencyKey: uuid.New(), CommandHash: "registration", Content: "Письмо", PagesCount: 1,
			Correspondents: senders, SenderSignatory: "Иванов", SignatoryOrganization: selected,
		}, "CREATE", "Зарегистрировано %s")
	}
	single, err := register([]models.DocumentCorrespondentRegistration{first}, "")
	require.NoError(t, err)
	require.Equal(t, "Первая", single.SignatoryOrganization)
	both := []models.DocumentCorrespondentRegistration{first, second}
	for _, invalid := range []string{"", "Посторонняя"} {
		_, err := register(both, invalid)
		require.Error(t, err)
	}
	multi, err := register(both, "  Вторая\t")
	require.NoError(t, err)
	require.Equal(t, "Вторая", multi.SignatoryOrganization)
	directory := NewReferenceRepository(wrapped)
	contacts, err := directory.ListDocumentPeople("contacts", "Вторая")
	require.NoError(t, err)
	require.Len(t, contacts, 1)
	require.NoError(t, directory.SaveDocumentPerson("contacts", uuid.MustParse(contacts[0].ID), "Петров", nil))
	reread, err := repo.GetByID(multi.ID)
	require.NoError(t, err)
	require.Equal(t, "Петров", reread.SenderSignatory)
	unchanged, err := repo.GetByID(single.ID)
	require.NoError(t, err)
	require.Equal(t, "Иванов", unchanged.SenderSignatory)
}
