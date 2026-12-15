package config

import (
	"fmt"
	"strings"
	"time"
)

const (
	defaultDBConnectTimeout   = 10 * time.Second
	defaultDBStatementTimeout = 30 * time.Second
	defaultDBLockTimeout      = 5 * time.Second
)

type BackupConfig struct {
	Directory string `json:"-"`
	KeyFile   string `json:"-"`
	MaxBytes  int64  `json:"-"`
}

type Config struct {
	Backup   BackupConfig       `json:"-"`
	Database DatabaseConfig     `json:"database"`
	Seq      SeqConfig          `json:"seq"`
	Outbox   OutboxWorkerConfig `json:"outbox,omitempty"`
	Server   ServerConfig       `json:"server,omitempty"`
}

type ServerConfig struct {
	ListenAddress   string `json:"listenAddress,omitempty"`
	SessionTTLHours int    `json:"sessionTtlHours,omitempty"`
}

type OutboxWorkerConfig struct {
	PollingIntervalSeconds   int `json:"pollingIntervalSeconds,omitempty"`
	BatchSize                int `json:"batchSize,omitempty"`
	StaleClaimTimeoutSeconds int `json:"staleClaimTimeoutSeconds,omitempty"`
	ConsumerTimeoutSeconds   int `json:"consumerTimeoutSeconds,omitempty"`
	ProcessedRetentionDays   int `json:"processedRetentionDays,omitempty"`
	CleanupIntervalMinutes   int `json:"cleanupIntervalMinutes,omitempty"`
}

type SeqConfig struct {
	ReadKeyFile string `json:"-"`
	URL         string `json:"url"`
	Enabled     bool   `json:"enabled"`
}

type DatabaseConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password"`
	DBName   string `json:"dbname"`
	SSLMode  string `json:"sslmode"`
}

// ConnectionString формирует строку подключения к базе данных.
func (d DatabaseConfig) ConnectionString() string {
	return fmt.Sprintf("%s statement_timeout=%d lock_timeout=%d",
		d.ConnectionParameters(), defaultDBStatementTimeout.Milliseconds(), defaultDBLockTimeout.Milliseconds())
}

// ConnectionParameters formats libpq connection settings without server query timeouts.
func (d DatabaseConfig) ConnectionParameters() string {
	quote := func(value string) string {
		return "'" + strings.NewReplacer("\\", "\\\\", "'", "\\'").Replace(value) + "'"
	}
	return fmt.Sprintf("host=%s port=%d user=%s password=%s dbname=%s sslmode=%s connect_timeout=%d",
		quote(d.Host), d.Port, quote(d.User), quote(d.Password), quote(d.DBName), quote(d.SSLMode),
		int(defaultDBConnectTimeout/time.Second))
}
