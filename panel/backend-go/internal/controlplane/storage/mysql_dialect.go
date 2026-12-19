package storage

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/migrator"
	"gorm.io/gorm/schema"
)

// mysqlDialector adapts the shared gorm models to MySQL without changing the
// SQLite or PostgreSQL schema. The models are written for the other two
// databases, where an untyped string is always an unbounded text column that
// may be indexed and may carry a literal default. The stock MySQL dialector
// instead turns every string with a default, primary key or plain index into
// varchar(191) and every other string into longtext, which on MySQL 8.4:
//
//   - truncates or rejects JSON and free-text values longer than 191
//     characters whenever the field carries a default;
//   - creates uniqueIndex columns as longtext, which MySQL cannot index;
//   - emits literal TEXT defaults, which MySQL rejects;
//   - emits AUTO_INCREMENT on a singleton key guarded by a CHECK constraint,
//     which MySQL rejects (error 3818).
//
// The adapter therefore maps indexed strings to varchar(191) (or to the width
// of a MySQL-only mysqlsize tag, which the other dialects ignore), other
// untyped strings to longtext, writes TEXT/JSON/BLOB defaults as expression defaults
// (MySQL 8.0.13+), and leaves CHECK-guarded singleton keys without
// AUTO_INCREMENT. Explicit size and type tags are honoured unchanged.
//
// Tables use the binary, NO PAD collation utf8mb4_0900_bin (see
// mysqlBinaryCollation), so string equality, uniqueness and lookups compare
// exactly as on SQLite and PostgreSQL and as Go map keys do.
//
// Two query differences are handled as well: MySQL accepts OFFSET only after
// LIMIT, and the driver writes a zero time.Time as 0000-00-00, which the
// default NO_ZERO_DATE/NO_ZERO_IN_DATE modes reject (see mysqlSessionDSN).
type mysqlDialector struct {
	*mysql.Dialector
}

func newMySQLDialector(dsn string) gorm.Dialector {
	return mysqlDialector{Dialector: mysql.Open(mysqlSessionDSN(dsn)).(*mysql.Dialector)}
}

// mysqlZeroDateSQLMode keeps the server's SQL mode (including strict mode)
// but allows zero dates. The models store an unset time.Time in NOT NULL and
// nullable DATETIME columns; SQLite and PostgreSQL keep it as year 1, and the
// driver sends it to MySQL as 0000-00-00, which it reads back as time.Time{}.
const mysqlZeroDateSQLMode = "REPLACE(REPLACE(@@SESSION.sql_mode,'NO_ZERO_IN_DATE',''),'NO_ZERO_DATE','')"

// mysqlSessionDSN adds the zero-date SQL mode to dsn unless the operator set
// sql_mode explicitly. The driver applies DSN parameters with SET on every new
// connection.
func mysqlSessionDSN(dsn string) string {
	parsed, ok := mysql.Open(dsn).(*mysql.Dialector)
	if !ok || parsed.DSNConfig == nil {
		return dsn
	}
	if _, set := parsed.DSNConfig.Params["sql_mode"]; set {
		return dsn
	}
	// Rebuild the DSN from the parsed config instead of appending text, so a
	// '?' inside the password or a DSN without a query string is handled.
	cfg := parsed.DSNConfig.Clone()
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["sql_mode"] = mysqlZeroDateSQLMode
	return cfg.FormatDSN()
}

// mysqlMaxRows is the documented MySQL idiom for an unbounded LIMIT.
const mysqlMaxRows = "18446744073709551615"

func (d mysqlDialector) Initialize(db *gorm.DB) error {
	if err := d.Dialector.Initialize(db); err != nil {
		return err
	}
	db.ClauseBuilders["LIMIT"] = func(c clause.Clause, builder clause.Builder) {
		if limit, ok := c.Expression.(clause.Limit); ok && (limit.Limit == nil || *limit.Limit < 0) && limit.Offset > 0 {
			builder.WriteString("LIMIT " + mysqlMaxRows + " OFFSET ")
			builder.AddVar(builder, limit.Offset)
			return
		}
		c.Build(builder)
	}
	return nil
}

// mysqlIndexedStringSize is the widest utf8mb4 varchar whose full value fits
// in one InnoDB index key part (767 bytes on the compact row formats, and four
// such columns fit in the 3072-byte composite key limit).
const mysqlIndexedStringSize = 191

func (d mysqlDialector) DataTypeOf(field *schema.Field) string {
	switch field.DataType {
	case schema.String:
		if field.Size == 0 && d.DefaultStringSize == 0 {
			if size, err := strconv.Atoi(strings.TrimSpace(field.TagSettings["MYSQLSIZE"])); err == nil && size > 0 {
				return fmt.Sprintf("varchar(%d)", size)
			}
			if field.PrimaryKey || mysqlFieldIsIndexed(field) {
				return fmt.Sprintf("varchar(%d)", mysqlIndexedStringSize)
			}
			return "longtext"
		}
	case schema.Int, schema.Uint:
		if field.AutoIncrement && strings.TrimSpace(field.TagSettings["CHECK"]) != "" {
			// MySQL rejects a CHECK constraint on an AUTO_INCREMENT column.
			// Such keys are singletons that are always written explicitly.
			plain := *field
			plain.AutoIncrement = false
			return d.Dialector.DataTypeOf(&plain)
		}
	}
	return d.Dialector.DataTypeOf(field)
}

func mysqlFieldIsIndexed(field *schema.Field) bool {
	for _, key := range []string{"INDEX", "UNIQUEINDEX", "UNIQUE"} {
		if _, ok := field.TagSettings[key]; ok {
			return true
		}
	}
	return false
}

func (d mysqlDialector) Migrator(db *gorm.DB) gorm.Migrator {
	return mysqlMigrator{Migrator: mysql.Migrator{
		Migrator: migrator.Migrator{Config: migrator.Config{
			DB:        db,
			Dialector: d,
		}},
		Dialector: *d.Dialector,
	}}
}

type mysqlMigrator struct {
	mysql.Migrator
}

// mysqlLiteralDefaultForbidden reports whether MySQL rejects a literal default
// on a column of dataType.
func mysqlLiteralDefaultForbidden(dataType string) bool {
	dataType = strings.ToLower(strings.TrimSpace(dataType))
	for _, prefix := range []string{"tinytext", "text", "mediumtext", "longtext", "json", "tinyblob", "blob", "mediumblob", "longblob", "geometry"} {
		if dataType == prefix || strings.HasPrefix(dataType, prefix+" ") || strings.HasPrefix(dataType, prefix+"(") {
			return true
		}
	}
	return false
}

// mysqlBinaryCollation compares strings by code point without trimming
// trailing spaces. MySQL's default utf8mb4_0900_ai_ci folds case and accents,
// and utf8mb4_bin still ignores trailing spaces (PAD SPACE), so either would
// let 'Edge-A', 'edge-a' and 'edge-a ' match one resource binding.
const mysqlBinaryCollation = "utf8mb4_0900_bin"

const mysqlTableOptions = "CHARACTER SET utf8mb4 COLLATE " + mysqlBinaryCollation

// CreateTable creates tables with the binary collation unless the caller set
// its own gorm:table_options.
func (m mysqlMigrator) CreateTable(values ...any) error {
	if _, set := m.DB.Get("gorm:table_options"); set {
		return m.Migrator.CreateTable(values...)
	}
	next := m
	next.Migrator.Migrator.DB = m.DB.Set("gorm:table_options", mysqlTableOptions)
	return next.Migrator.CreateTable(values...)
}

// convertMySQLTablesToBinaryCollation converts the tables of models that a
// database created them with another collation (the server default, or an
// earlier release) to mysqlBinaryCollation. Converting from a case- or
// space-insensitive collation cannot create duplicate keys. Tables that
// already use it are left alone, so a restart issues no DDL. Other drivers are
// unchanged.
func convertMySQLTablesToBinaryCollation(ctx context.Context, db *gorm.DB, models []any) error {
	if db.Dialector.Name() != "mysql" {
		return nil
	}
	tables := make([]string, 0, len(models))
	for _, model := range models {
		statement := &gorm.Statement{DB: db}
		if err := statement.Parse(model); err != nil {
			return err
		}
		tables = append(tables, statement.Schema.Table)
	}
	var pending []string
	if err := db.WithContext(ctx).Raw(`
		SELECT t.table_name
		FROM information_schema.tables t
		WHERE t.table_schema = DATABASE() AND t.table_name IN ?
		  AND (t.table_collation <> ? OR EXISTS (
		    SELECT 1 FROM information_schema.columns c
		    WHERE c.table_schema = t.table_schema AND c.table_name = t.table_name
		      AND c.collation_name IS NOT NULL AND c.collation_name <> ?))
		ORDER BY t.table_name`, tables, mysqlBinaryCollation, mysqlBinaryCollation).Scan(&pending).Error; err != nil {
		return err
	}
	for _, table := range pending {
		if err := db.WithContext(ctx).Exec("ALTER TABLE ? CONVERT TO "+mysqlTableOptions, clause.Table{Name: table}).Error; err != nil {
			return fmt.Errorf("convert MySQL table %s to %s: %w", table, mysqlBinaryCollation, err)
		}
	}
	return nil
}

// columnDefault returns the DEFAULT clause for columns whose literal default
// MySQL rejects: TEXT/JSON/BLOB columns get an expression default and
// fractional-second DATETIME columns get CURRENT_TIMESTAMP with the column's
// precision.
func (m mysqlMigrator) columnDefault(field *schema.Field) (string, bool) {
	if !field.HasDefaultValue {
		return "", false
	}
	dataType := m.Migrator.Migrator.DataTypeOf(field)
	if field.DefaultValueInterface != nil && mysqlLiteralDefaultForbidden(dataType) {
		return " DEFAULT (" + m.Dialector.Explain("?", field.DefaultValueInterface) + ")", true
	}
	if field.DataType == schema.Time && mysqlIsCurrentTimestamp(field.DefaultValue) && field.Precision > 0 {
		return fmt.Sprintf(" DEFAULT CURRENT_TIMESTAMP(%d)", field.Precision), true
	}
	return "", false
}

func mysqlIsCurrentTimestamp(value string) bool {
	value = strings.ToUpper(strings.TrimSpace(value))
	return value == "CURRENT_TIMESTAMP" || value == "CURRENT_TIMESTAMP()"
}

func (m mysqlMigrator) FullDataTypeOf(field *schema.Field) clause.Expr {
	defaultClause, custom := m.columnDefault(field)
	if !custom {
		return m.Migrator.FullDataTypeOf(field)
	}
	expr := clause.Expr{SQL: m.Migrator.Migrator.DataTypeOf(field)}
	if field.NotNull {
		expr.SQL += " NOT NULL"
	}
	expr.SQL += defaultClause
	if value, ok := field.TagSettings["COMMENT"]; ok {
		expr.SQL += " COMMENT " + m.Dialector.Explain("?", value)
	}
	return expr
}

// AddColumn and AlterColumn repeat the stock MySQL statements so that they use
// this migrator's column definition.
func (m mysqlMigrator) AddColumn(value any, name string) error {
	return m.RunWithValue(value, func(stmt *gorm.Statement) error {
		field := stmt.Schema.LookUpField(name)
		if field == nil {
			return fmt.Errorf("failed to look up field with name: %s", name)
		}
		if field.IgnoreMigration {
			return nil
		}
		fieldType := m.FullDataTypeOf(field)
		column := clause.Column{Name: field.DBName}
		statement := "ALTER TABLE ? ADD ? ?"
		values := []any{m.CurrentTable(stmt), column, fieldType}
		if field.PrimaryKey || strings.Contains(strings.ToLower(fieldType.SQL), "auto_increment") {
			statement += ", ADD PRIMARY KEY (?)"
			values = append(values, column)
		}
		return m.DB.Exec(statement, values...).Error
	})
}

func (m mysqlMigrator) AlterColumn(value any, name string) error {
	return m.RunWithValue(value, func(stmt *gorm.Statement) error {
		if stmt.Schema != nil {
			if field := stmt.Schema.LookUpField(name); field != nil {
				fullDataType := m.FullDataTypeOf(field)
				if m.Dialector.DontSupportRenameColumnUnique {
					fullDataType.SQL = strings.Replace(fullDataType.SQL, " UNIQUE ", " ", 1)
				}
				return m.DB.Exec("ALTER TABLE ? MODIFY COLUMN ? ?", m.CurrentTable(stmt), clause.Column{Name: field.DBName}, fullDataType).Error
			}
		}
		return fmt.Errorf("failed to look up field with name: %s", name)
	})
}

// MigrateColumn compares the defaults written by columnDefault by value. MySQL
// reports DEFAULT ('[]') as _utf8mb4\'[]\' and CURRENT_TIMESTAMP(3) with its
// precision, which the generic comparison would treat as a changed default on
// every start.
func (m mysqlMigrator) MigrateColumn(value any, field *schema.Field, columnType gorm.ColumnType) error {
	if _, custom := m.columnDefault(field); custom {
		columnType = mysqlExpressionDefaultColumn{mysqlColumnType: columnType}
	}
	return m.Migrator.MigrateColumn(value, field, columnType)
}

var mysqlExpressionDefaultPattern = regexp.MustCompile(`^_[A-Za-z0-9]+\\'(.*)\\'$`)

// mysqlColumnType names the embedded interface so that its ColumnType method
// is promoted instead of clashing with the field name.
type mysqlColumnType = gorm.ColumnType

type mysqlExpressionDefaultColumn struct {
	mysqlColumnType
}

func (c mysqlExpressionDefaultColumn) DefaultValue() (string, bool) {
	value, ok := c.mysqlColumnType.DefaultValue()
	if !ok {
		return value, ok
	}
	return mysqlExpressionDefaultValue(value), true
}

func mysqlExpressionDefaultValue(reported string) string {
	if strings.HasPrefix(strings.ToUpper(reported), "CURRENT_TIMESTAMP(") {
		return "CURRENT_TIMESTAMP"
	}
	match := mysqlExpressionDefaultPattern.FindStringSubmatch(reported)
	if match == nil {
		return reported
	}
	return strings.NewReplacer(`\\`, `\`, `\'`, `'`).Replace(match[1])
}
