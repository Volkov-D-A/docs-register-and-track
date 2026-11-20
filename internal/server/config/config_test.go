package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDatabaseConfigConnectionString(t *testing.T) {
	// Проверка формирования строки подключения (ConnectionString)
	dbCfg := DatabaseConfig{
		Host:     "localhost",
		Port:     5432,
		User:     "testuser",
		Password: `test pass'with\slash`,
		DBName:   "testdb",
		SSLMode:  "disable",
	}

	expected := `host='localhost' port=5432 user='testuser' password='test pass\'with\\slash' dbname='testdb' sslmode='disable' connect_timeout=10 statement_timeout=30000 lock_timeout=5000`
	assert.Equal(t, expected, dbCfg.ConnectionString())
}
