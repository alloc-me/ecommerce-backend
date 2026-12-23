package config

import (
	"testing"
	"time"
)

func TestNewReadsInboxAndDatabaseEnvironment(t *testing.T) {
	t.Setenv("POSTGRES_PORT", "5543")
	t.Setenv("INBOX_WORKERS", "3")
	t.Setenv("INBOX_SEND_TIMEOUT", "750ms")

	cfg, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.PG.Port != "5543" || cfg.Inbox.Workers != 3 || cfg.Inbox.SendTimeout != 750*time.Millisecond {
		t.Fatalf("environment values = port %s, workers %d, send timeout %s",
			cfg.PG.Port, cfg.Inbox.Workers, cfg.Inbox.SendTimeout)
	}
}
