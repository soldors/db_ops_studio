package settings

import (
	"strings"
	"testing"

	"db_ops_studio/internal/config"
)

func TestParsePort(t *testing.T) {
	if p, err := parsePort("1433"); err != nil || p != 1433 {
		t.Fatalf("1433 => %d, %v", p, err)
	}
	if p, err := parsePort(""); err != nil || p != 0 {
		t.Fatalf("empty => %d, %v", p, err)
	}
	if _, err := parsePort("abc"); err == nil {
		t.Fatal("abc should fail")
	}
}

func TestMSSQLDSN(t *testing.T) {
	p := config.ConnectionProfile{Type: config.ProfileMSSQL, Host: "127.0.0.1", Port: 1433, User: "sa", Password: "p@ss", Database: "ERP"}
	dsn := mssqlDSN(p)
	for _, want := range []string{"sqlserver://", "sa:p%40ss@", "127.0.0.1:1433", "database=ERP"} {
		if !strings.Contains(dsn, want) {
			t.Fatalf("dsn %q missing %q", dsn, want)
		}
	}
}

func TestOracleDSN(t *testing.T) {
	p := config.ConnectionProfile{Type: config.ProfileOracle, Host: "10.0.0.8", Port: 1521, User: "system", Password: "oracle", Service: "ORCL"}
	dsn := oracleDSN(p)
	if !strings.Contains(dsn, "oracle://system:oracle@10.0.0.8:1521/ORCL") {
		t.Fatalf("unexpected dsn %q", dsn)
	}
}
