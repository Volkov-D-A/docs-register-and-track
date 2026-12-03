package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
)

const rollbackAuditFilename = "migration-rollback-audit.jsonl"

type rollbackAuditEntry struct {
	OperationID     uuid.UUID `json:"operationId"`
	AdministratorID uuid.UUID `json:"administratorId"`
	BackupReference string    `json:"backupReference"`
	Outcome         string    `json:"outcome"`
	RecordedAt      time.Time `json:"recordedAt"`
}

func recordRollbackAudit(directory string, entry rollbackAuditEntry) error {
	if !filepath.IsAbs(directory) {
		return fmt.Errorf("a persistent backup directory is required for rollback audit")
	}
	entry.RecordedAt = time.Now().UTC()
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(directory, rollbackAuditFilename), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, writeErr := file.Write(append(data, '\n'))
	if err := errors.Join(writeErr, file.Sync(), file.Close()); err != nil {
		return err
	}
	parent, err := os.Open(directory)
	if err != nil {
		return err
	}
	return errors.Join(parent.Sync(), parent.Close())
}
