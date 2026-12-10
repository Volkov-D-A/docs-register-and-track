package repository

import (
	"database/sql"
	"github.com/google/uuid"
	"strings"

	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
	"github.com/Volkov-D-A/docs-register-and-track/internal/models"
)

func (r *ReferenceRepository) ListDocumentPeople(directory, organization string) ([]dto.DocumentPerson, error) {
	var query string
	var args []any
	switch directory {
	case "authors":
		query = "SELECT id, name, '' FROM resolution_authors ORDER BY name"
	case "contacts":
		query = "SELECT p.id,p.name,o.name FROM organization_contacts p JOIN organizations o ON o.id=p.organization_id WHERE ($1='' OR o.name=$1) ORDER BY o.name,p.name"
		args = []any{organization}
	default:
		return nil, models.NewBadRequest("неизвестный справочник")
	}
	rows, err := r.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []dto.DocumentPerson{}
	for rows.Next() {
		var item dto.DocumentPerson
		if err := rows.Scan(&item.ID, &item.Name, &item.Organization); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *ReferenceRepository) SaveDocumentPerson(directory string, id uuid.UUID, name string, effects []models.OutboxEvent) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return models.NewBadRequest("укажите имя")
	}
	if directory == "authors" && id == uuid.Nil {
		return r.execWithOutbox("INSERT INTO resolution_authors(name) VALUES($1)", []any{name}, effects)
	}
	var query string
	switch directory {
	case "authors":
		query = "UPDATE resolution_authors SET name=$1 WHERE id=$2"
	case "contacts":
		query = "UPDATE organization_contacts SET name=$1 WHERE id=$2"
	default:
		return models.NewBadRequest("неизвестный справочник")
	}
	return r.execWithOutbox(query, []any{name, id}, effects)
}

func saveOrganizationContact(tx *sql.Tx, organization uuid.UUID, name string) error {
	if name == "" {
		return nil
	}
	_, err := tx.Exec(`INSERT INTO organization_contacts(organization_id,name) VALUES($1,$2) ON CONFLICT (organization_id,name) DO NOTHING`, organization, name)
	return err
}

func resolveIncomingSignatory(tx *sql.Tx, senders []models.DocumentCorrespondentRegistration, name, organization string) (*uuid.UUID, error) {
	if name == "" {
		return nil, nil
	}
	if len(senders) == 0 {
		return nil, models.NewBadRequest("для подписанта нужна организация")
	}
	organization = strings.TrimSpace(organization)
	sender := senders[0]
	if organization != "" {
		selected := false
		for _, item := range senders {
			if item.CorrespondentName == organization {
				sender = item
				selected = true
				break
			}
		}
		if !selected {
			return nil, models.NewBadRequest("организация подписанта должна входить в число корреспондентов")
		}
	} else {
		for _, other := range senders[1:] {
			if sender.CorrespondentName != other.CorrespondentName || sender.CorrespondentOrgID != other.CorrespondentOrgID {
				return nil, models.NewBadRequest("выберите организацию подписанта из корреспондентов")
			}
		}
	}
	id := sender.CorrespondentOrgID
	if id == uuid.Nil {
		org, err := findOrCreateOrganization(tx, sender.CorrespondentName)
		if err != nil {
			return nil, err
		}
		id = org.ID
	}
	if err := saveOrganizationContact(tx, id, name); err != nil {
		return nil, err
	}
	return &id, nil
}

func (r *ReferenceRepository) DeleteDocumentPerson(directory string, id uuid.UUID, effects []models.OutboxEvent) error {
	var query string
	switch directory {
	case "authors":
		query = "DELETE FROM resolution_authors WHERE id=$1"
	case "contacts":
		query = "DELETE FROM organization_contacts WHERE id=$1"
	default:
		return models.NewBadRequest("неизвестный справочник")
	}
	return r.execWithOutbox(query, []any{id}, effects)
}
