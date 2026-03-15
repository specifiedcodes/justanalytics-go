package instrumentation

import (
	"testing"
)

func TestTruncateQuery(t *testing.T) {
	short := "SELECT * FROM users"
	if truncateQuery(short) != short {
		t.Error("short query should not be truncated")
	}

	// Create a long query
	long := ""
	for i := 0; i < 3000; i++ {
		long += "x"
	}
	result := truncateQuery(long)
	if len(result) != 2048+3 { // 2048 + "..."
		t.Errorf("truncated length = %d, want %d", len(result), 2048+3)
	}
	if result[len(result)-3:] != "..." {
		t.Error("should end with ...")
	}
}

func TestWrapDB_NilName(t *testing.T) {
	// WrapDB with empty name should default to "sql"
	w := WrapDB(nil, "")
	if w.name != "sql" {
		t.Errorf("name = %q, want %q", w.name, "sql")
	}
}

func TestWrapDB_CustomName(t *testing.T) {
	w := WrapDB(nil, "mydb")
	if w.name != "mydb" {
		t.Errorf("name = %q, want %q", w.name, "mydb")
	}
}

func TestWrapDB_DB_Returns_Underlying(t *testing.T) {
	w := WrapDB(nil, "test")
	if w.DB() != nil {
		t.Error("DB() should return nil when wrapped with nil")
	}
}
