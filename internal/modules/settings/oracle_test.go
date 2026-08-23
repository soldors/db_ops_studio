package settings

import (
	"context"
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

func TestOracleDSNFallsBackToDatabaseService(t *testing.T) {
	p := config.ConnectionProfile{Type: config.ProfileOracle, Host: "db.example", Port: 1521, User: "scott", Password: "secret", Database: "ORCL"}
	dsn := oracleDSN(p)
	if !strings.Contains(dsn, "/ORCL") || !strings.Contains(dsn, "PROGRAM=DBOpsStudio2026") {
		t.Fatalf("dsn = %q", dsn)
	}
}

func TestOracleMissingTargetFailsBeforeDriver(t *testing.T) {
	err := testProfile(context.Background(), config.ConnectionProfile{Type: config.ProfileOracle, Host: "db.example", Port: 1521, User: "scott"})
	if err == nil || !strings.Contains(err.Error(), "Service Name/SID") {
		t.Fatalf("error = %v", err)
	}
}
