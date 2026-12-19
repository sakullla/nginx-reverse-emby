package storage

import (
	"testing"

	mysqldriver "github.com/go-sql-driver/mysql"
)

func TestMySQLSessionDSNAddsZeroDateModeWithoutCorruptingTheDSN(t *testing.T) {
	cases := []struct {
		name   string
		dsn    string
		user   string
		passwd string
		dbName string
	}{
		{name: "with query", dsn: "nre:nre@tcp(mysql:3306)/nre?parseTime=true&charset=utf8mb4", user: "nre", passwd: "nre", dbName: "nre"},
		{name: "question mark in password, no query", dsn: "u:pa?ss@tcp(h:3306)/db", user: "u", passwd: "pa?ss", dbName: "db"},
		{name: "ampersand in password", dsn: "u:p&w@tcp(h:3306)/db?parseTime=true", user: "u", passwd: "p&w", dbName: "db"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out := mysqlSessionDSN(tc.dsn)
			cfg, err := mysqldriver.ParseDSN(out)
			if err != nil {
				t.Fatalf("ParseDSN(%q) error = %v", out, err)
			}
			if cfg.User != tc.user || cfg.Passwd != tc.passwd || cfg.DBName != tc.dbName {
				t.Fatalf("mysqlSessionDSN(%q) = %q: user=%q passwd=%q db=%q", tc.dsn, out, cfg.User, cfg.Passwd, cfg.DBName)
			}
			if cfg.Params["sql_mode"] != mysqlZeroDateSQLMode {
				t.Fatalf("sql_mode = %q, want %q", cfg.Params["sql_mode"], mysqlZeroDateSQLMode)
			}
		})
	}
}

func TestMySQLSessionDSNKeepsOperatorSQLMode(t *testing.T) {
	dsn := "u:p@tcp(h:3306)/db?sql_mode=%27STRICT_TRANS_TABLES%27"
	if got := mysqlSessionDSN(dsn); got != dsn {
		t.Fatalf("mysqlSessionDSN() = %q, want the operator DSN unchanged", got)
	}
}
