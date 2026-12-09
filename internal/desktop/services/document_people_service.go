package services

import (
	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
)

type DocumentPeopleService struct{ client *serverclient.Client }

func NewDocumentPeopleService(client *serverclient.Client) *DocumentPeopleService {
	return &DocumentPeopleService{client: client}
}
func (s *DocumentPeopleService) List(directory, organization string) ([]dto.DocumentPerson, error) {
	ctx, cancel := referenceContext()
	defer cancel()
	return s.client.ListDocumentPeople(ctx, directory, organization)
}
func (s *DocumentPeopleService) Save(directory, id, name string) error {
	ctx, cancel := referenceContext()
	defer cancel()
	return s.client.SaveDocumentPerson(ctx, directory, id, name)
}

func (s *DocumentPeopleService) Delete(directory, id string) error {
	ctx, cancel := referenceContext()
	defer cancel()
	return s.client.DeleteDocumentPerson(ctx, directory, id)
}
