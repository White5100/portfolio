package db

import "testing"

func TestSplitSQLKeepsStatementAfterComment(t *testing.T) {
	input := "-- migration comment\nalter table events add column scenario_id text;\n-- another comment\nupdate events set scenario_id = 'x';\n"
	statements := splitSQL(input)
	if len(statements) != 2 {
		t.Fatalf("expected 2 statements, got %d: %#v", len(statements), statements)
	}
	if statements[0] != "alter table events add column scenario_id text" {
		t.Fatalf("unexpected first statement: %q", statements[0])
	}
	if statements[1] != "update events set scenario_id = 'x'" {
		t.Fatalf("unexpected second statement: %q", statements[1])
	}
}
