package services

import (
	"context"
	"errors"
	"time"

	"github.com/Volkov-D-A/docs-register-and-track/internal/desktop/serverclient"
	"github.com/Volkov-D-A/docs-register-and-track/internal/dto"
)

var errServerNomenclatureClientNotConfigured = errors.New("docflow-server nomenclature client is not configured")

// NomenclatureService is the Wails adapter for server-owned nomenclature use cases.
type NomenclatureService struct {
	server serverclient.NomenclatureClient
}

func NewNomenclatureService(client serverclient.NomenclatureClient) *NomenclatureService {
	return &NomenclatureService{server: client}
}

func (s *NomenclatureService) GetAll(year int, kindCode string) ([]dto.Nomenclature, error) {
	if s.server == nil {
		return nil, errServerNomenclatureClientNotConfigured
	}
	ctx, cancel := nomenclatureContext()
	defer cancel()
	return s.server.ListNomenclature(ctx, year, kindCode)
}

func (s *NomenclatureService) GetActiveForKind(kindCode string) ([]dto.Nomenclature, error) {
	if s.server == nil {
		return nil, errServerNomenclatureClientNotConfigured
	}
	ctx, cancel := nomenclatureContext()
	defer cancel()
	return s.server.ListActiveNomenclature(ctx, kindCode)
}

func (s *NomenclatureService) Create(name, index string, year int, kindCodes []string, separator, numberingMode string, startNumber int) (*dto.Nomenclature, error) {
	if s.server == nil {
		return nil, errServerNomenclatureClientNotConfigured
	}
	ctx, cancel := nomenclatureContext()
	defer cancel()
	return s.server.CreateNomenclature(ctx, name, index, year, kindCodes, separator, numberingMode, startNumber)
}

func (s *NomenclatureService) Update(id, name, index string, year int, kindCodes []string, separator, numberingMode string, isActive bool) (*dto.Nomenclature, error) {
	if s.server == nil {
		return nil, errServerNomenclatureClientNotConfigured
	}
	ctx, cancel := nomenclatureContext()
	defer cancel()
	return s.server.UpdateNomenclature(ctx, id, name, index, year, kindCodes, separator, numberingMode, isActive)
}

func (s *NomenclatureService) Delete(id string) error {
	if s.server == nil {
		return errServerNomenclatureClientNotConfigured
	}
	ctx, cancel := nomenclatureContext()
	defer cancel()
	return s.server.DeleteNomenclature(ctx, id)
}

func nomenclatureContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 15*time.Second)
}
