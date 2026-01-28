package api

import (
	"testing"
)

func TestExtractSQLMeta_SELECT(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantOp    string
		wantTable string
	}{
		{
			name:      "simple select",
			sql:       "SELECT * FROM users",
			wantOp:    "SELECT",
			wantTable: "users",
		},
		{
			name:      "select with schema",
			sql:       "SELECT id, name FROM schema.users WHERE id = 1",
			wantOp:    "SELECT",
			wantTable: "schema.users",
		},
		{
			name:      "select with quoted table",
			sql:       `SELECT * FROM "Users"`,
			wantOp:    "SELECT",
			wantTable: "Users",
		},
		{
			name:      "select with backtick table",
			sql:       "SELECT * FROM `users`",
			wantOp:    "SELECT",
			wantTable: "users",
		},
		{
			name:      "select with bracket table",
			sql:       "SELECT * FROM [users]",
			wantOp:    "SELECT",
			wantTable: "users",
		},
		{
			name:      "select lowercase",
			sql:       "select id from products",
			wantOp:    "SELECT",
			wantTable: "products",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := ExtractSQLMeta(tt.sql)
			if meta.Op != tt.wantOp {
				t.Errorf("ExtractSQLMeta(%q).Op = %q, want %q", tt.sql, meta.Op, tt.wantOp)
			}
			if len(meta.Tables) == 0 || meta.Tables[0] != tt.wantTable {
				t.Errorf("ExtractSQLMeta(%q).Tables[0] = %q, want %q", tt.sql, firstOrEmpty(meta.Tables), tt.wantTable)
			}
		})
	}
}

func TestExtractSQLMeta_INSERT(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantOp    string
		wantTable string
		wantCols  []string
	}{
		{
			name:      "insert with columns",
			sql:       "INSERT INTO users (id, name, email) VALUES (1, 'test', 'test@test.com')",
			wantOp:    "INSERT",
			wantTable: "users",
			wantCols:  []string{"id", "name", "email"},
		},
		{
			name:      "insert without columns",
			sql:       "INSERT INTO users VALUES (1, 'test')",
			wantOp:    "INSERT",
			wantTable: "users",
			wantCols:  []string{},
		},
		{
			name:      "insert lowercase",
			sql:       "insert into products (sku) values ('ABC')",
			wantOp:    "INSERT",
			wantTable: "products",
			wantCols:  []string{"sku"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := ExtractSQLMeta(tt.sql)
			if meta.Op != tt.wantOp {
				t.Errorf("ExtractSQLMeta(%q).Op = %q, want %q", tt.sql, meta.Op, tt.wantOp)
			}
			if len(meta.Tables) == 0 || meta.Tables[0] != tt.wantTable {
				t.Errorf("ExtractSQLMeta(%q).Tables[0] = %q, want %q", tt.sql, firstOrEmpty(meta.Tables), tt.wantTable)
			}
			if len(meta.Cols) != len(tt.wantCols) {
				t.Errorf("ExtractSQLMeta(%q).Cols = %v, want %v", tt.sql, meta.Cols, tt.wantCols)
			}
		})
	}
}

func TestExtractSQLMeta_UPDATE(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantOp    string
		wantTable string
	}{
		{
			name:      "simple update",
			sql:       "UPDATE users SET name = 'test' WHERE id = 1",
			wantOp:    "UPDATE",
			wantTable: "users",
		},
		{
			name:      "update lowercase",
			sql:       "update products set price = 10.0",
			wantOp:    "UPDATE",
			wantTable: "products",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := ExtractSQLMeta(tt.sql)
			if meta.Op != tt.wantOp {
				t.Errorf("ExtractSQLMeta(%q).Op = %q, want %q", tt.sql, meta.Op, tt.wantOp)
			}
			if len(meta.Tables) == 0 || meta.Tables[0] != tt.wantTable {
				t.Errorf("ExtractSQLMeta(%q).Tables[0] = %q, want %q", tt.sql, firstOrEmpty(meta.Tables), tt.wantTable)
			}
		})
	}
}

func TestExtractSQLMeta_DELETE(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantOp    string
		wantTable string
	}{
		{
			name:      "simple delete",
			sql:       "DELETE FROM users WHERE id = 1",
			wantOp:    "DELETE",
			wantTable: "users",
		},
		{
			name:      "delete all",
			sql:       "delete from products",
			wantOp:    "DELETE",
			wantTable: "products",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := ExtractSQLMeta(tt.sql)
			if meta.Op != tt.wantOp {
				t.Errorf("ExtractSQLMeta(%q).Op = %q, want %q", tt.sql, meta.Op, tt.wantOp)
			}
			if len(meta.Tables) == 0 || meta.Tables[0] != tt.wantTable {
				t.Errorf("ExtractSQLMeta(%q).Tables[0] = %q, want %q", tt.sql, firstOrEmpty(meta.Tables), tt.wantTable)
			}
		})
	}
}

func TestExtractSQLMeta_DDL(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantOp    string
		wantTable string
	}{
		{
			name:      "create table",
			sql:       "CREATE TABLE users (id INT PRIMARY KEY)",
			wantOp:    "CREATE_TABLE",
			wantTable: "users",
		},
		{
			name:      "alter table",
			sql:       "ALTER TABLE users ADD COLUMN email VARCHAR(255)",
			wantOp:    "ALTER_TABLE",
			wantTable: "users",
		},
		{
			name:      "drop table",
			sql:       "DROP TABLE users",
			wantOp:    "DROP_TABLE",
			wantTable: "users",
		},
		{
			name:      "create index",
			sql:       "CREATE INDEX idx_users_email ON users (email)",
			wantOp:    "CREATE_INDEX",
			wantTable: "users",
		},
		{
			name:      "create unique index",
			sql:       "CREATE UNIQUE INDEX idx_users_email ON users (email)",
			wantOp:    "CREATE_INDEX",
			wantTable: "users",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := ExtractSQLMeta(tt.sql)
			if meta.Op != tt.wantOp {
				t.Errorf("ExtractSQLMeta(%q).Op = %q, want %q", tt.sql, meta.Op, tt.wantOp)
			}
			if len(meta.Tables) == 0 || meta.Tables[0] != tt.wantTable {
				t.Errorf("ExtractSQLMeta(%q).Tables[0] = %q, want %q", tt.sql, firstOrEmpty(meta.Tables), tt.wantTable)
			}
		})
	}
}

func TestExtractSQLMeta_MERGE(t *testing.T) {
	sql := "MERGE INTO users USING source ON users.id = source.id WHEN MATCHED THEN UPDATE SET name = source.name"
	meta := ExtractSQLMeta(sql)

	if meta.Op != "MERGE" {
		t.Errorf("ExtractSQLMeta().Op = %q, want MERGE", meta.Op)
	}
	if len(meta.Tables) == 0 || meta.Tables[0] != "users" {
		t.Errorf("ExtractSQLMeta().Tables[0] = %q, want users", firstOrEmpty(meta.Tables))
	}
}

func TestExtractSQLMeta_TRUNCATE(t *testing.T) {
	sql := "TRUNCATE TABLE users"
	meta := ExtractSQLMeta(sql)

	if meta.Op != "TRUNCATE" {
		t.Errorf("ExtractSQLMeta().Op = %q, want TRUNCATE", meta.Op)
	}
	if len(meta.Tables) == 0 || meta.Tables[0] != "users" {
		t.Errorf("ExtractSQLMeta().Tables[0] = %q, want users", firstOrEmpty(meta.Tables))
	}
}

func TestExtractSQLMeta_WithCTE(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantOp    string
		wantTable string
	}{
		{
			name:      "with select",
			sql:       "WITH cte AS (SELECT id FROM temp) SELECT * FROM users",
			wantOp:    "SELECT",
			wantTable: "temp", // Note: current regex captures first FROM table, even if in CTE
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := ExtractSQLMeta(tt.sql)
			if meta.Op != tt.wantOp {
				t.Errorf("ExtractSQLMeta(%q).Op = %q, want %q", tt.sql, meta.Op, tt.wantOp)
			}
			if len(meta.Tables) == 0 || meta.Tables[0] != tt.wantTable {
				t.Errorf("ExtractSQLMeta(%q).Tables[0] = %q, want %q", tt.sql, firstOrEmpty(meta.Tables), tt.wantTable)
			}
		})
	}
}

func TestExtractSQLMeta_CommentStripping(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantOp    string
		wantTable string
	}{
		{
			name:      "single line comment",
			sql:       "-- comment\nSELECT * FROM users",
			wantOp:    "SELECT",
			wantTable: "users",
		},
		{
			name:      "block comment",
			sql:       "/* comment */ SELECT * FROM users",
			wantOp:    "SELECT",
			wantTable: "users",
		},
		{
			name:      "multiple comments",
			sql:       "-- line 1\n-- line 2\n/* block */ SELECT * FROM users",
			wantOp:    "SELECT",
			wantTable: "users",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			meta := ExtractSQLMeta(tt.sql)
			if meta.Op != tt.wantOp {
				t.Errorf("ExtractSQLMeta(%q).Op = %q, want %q", tt.sql, meta.Op, tt.wantOp)
			}
			if len(meta.Tables) == 0 || meta.Tables[0] != tt.wantTable {
				t.Errorf("ExtractSQLMeta(%q).Tables[0] = %q, want %q", tt.sql, firstOrEmpty(meta.Tables), tt.wantTable)
			}
		})
	}
}

func TestExtractSQLMeta_Unknown(t *testing.T) {
	// Test statements that should return empty meta
	sqls := []string{
		"",
		"-- only comment",
		"EXPLAIN SELECT * FROM users",
		"GRANT SELECT ON users TO user1",
	}

	for _, sql := range sqls {
		meta := ExtractSQLMeta(sql)
		if meta.Op != "" {
			t.Errorf("ExtractSQLMeta(%q).Op = %q, want empty", sql, meta.Op)
		}
	}
}

func TestStripLeadingSQLComments(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{
			name: "no comments",
			sql:  "SELECT 1",
			want: "SELECT 1",
		},
		{
			name: "single line comment",
			sql:  "-- comment\nSELECT 1",
			want: "SELECT 1",
		},
		{
			name: "block comment",
			sql:  "/* comment */ SELECT 1",
			want: "SELECT 1",
		},
		{
			name: "multiple comments",
			sql:  "-- line\n/* block */   SELECT 1",
			want: "SELECT 1",
		},
		{
			name: "only comment",
			sql:  "-- only comment",
			want: "",
		},
		{
			name: "unclosed block comment",
			sql:  "/* unclosed",
			want: "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := stripLeadingSQLComments(tt.sql)
			if got != tt.want {
				t.Errorf("stripLeadingSQLComments(%q) = %q, want %q", tt.sql, got, tt.want)
			}
		})
	}
}

func TestContainsKeyword(t *testing.T) {
	tests := []struct {
		s       string
		keyword string
		want    bool
	}{
		{"SELECT * FROM users", "SELECT", true},
		{"SELECT * FROM users", "FROM", true},
		{"SELECT * FROM users", "INSERT", false},
		{"INSERTINTO", "INSERT", false}, // not a word boundary
		{"INSERT INTO users", "INSERT", true},
		{"", "SELECT", false},
	}

	for _, tt := range tests {
		got := containsKeyword(tt.s, tt.keyword)
		if got != tt.want {
			t.Errorf("containsKeyword(%q, %q) = %v, want %v", tt.s, tt.keyword, got, tt.want)
		}
	}
}

func firstOrEmpty(s []string) string {
	if len(s) > 0 {
		return s[0]
	}
	return ""
}
