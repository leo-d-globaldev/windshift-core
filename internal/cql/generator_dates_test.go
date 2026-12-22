package cql

import (
	"reflect"
	"strings"
	"testing"
)

// The planning plugins filter items by an overlapping date window:
// start_date <= to AND (end_date >= from OR end_date IS EMPTY).
func TestItemDateRangeQuery(t *testing.T) {
	const query = `start_date <= "2026-12-31" AND (end_date >= "2026-12-01" OR end_date IS EMPTY)`

	for _, driver := range []string{"postgres", "sqlite"} {
		t.Run(driver, func(t *testing.T) {
			sql, args, err := NewEvaluator(nil, nil, driver).EvaluateToSQL(query)
			if err != nil {
				t.Fatalf("EvaluateToSQL: %v", err)
			}

			for _, want := range []string{"i.start_date <= ?", "i.end_date >= ?", "i.end_date IS NULL"} {
				if !strings.Contains(sql, want) {
					t.Errorf("SQL %q does not contain %q", sql, want)
				}
			}
			if strings.Index(sql, "i.start_date") > strings.Index(sql, "i.end_date") {
				t.Errorf("start_date clause should come before end_date clause: %q", sql)
			}

			wantArgs := []any{"2026-12-31", "2026-12-01"}
			if !reflect.DeepEqual(args, wantArgs) {
				t.Errorf("args = %#v, want %#v", args, wantArgs)
			}
		})
	}
}

func TestItemDateFieldAliases(t *testing.T) {
	cases := map[string]string{
		"start_date": "i.start_date",
		"start-date": "i.start_date",
		"startDate":  "i.start_date",
		"end_date":   "i.end_date",
		"end-date":   "i.end_date",
		"endDate":    "i.end_date",
	}
	for field, column := range cases {
		t.Run(field, func(t *testing.T) {
			sql, args, err := NewEvaluator(nil, nil, "postgres").EvaluateToSQL(field + ` >= "2026-12-01"`)
			if err != nil {
				t.Fatalf("EvaluateToSQL: %v", err)
			}
			if want := column + " >= ?"; sql != want {
				t.Errorf("SQL = %q, want %q", sql, want)
			}
			if !reflect.DeepEqual(args, []any{"2026-12-01"}) {
				t.Errorf("args = %#v", args)
			}
		})
	}
}

// A custom field with the same name must not shadow the system column.
func TestItemDateFieldsWinOverCustomFields(t *testing.T) {
	fields := CustomFieldMap{"start_date": {ID: 7, FieldType: "date"}}
	sql, _, err := NewEvaluator(nil, fields, "postgres").EvaluateToSQL(`start_date <= "2026-12-31"`)
	if err != nil {
		t.Fatalf("EvaluateToSQL: %v", err)
	}
	if sql != "i.start_date <= ?" {
		t.Errorf("SQL = %q, want system column", sql)
	}
}

func TestItemDateFieldsInCompletion(t *testing.T) {
	found := map[string]bool{}
	for _, f := range itemCompletionFields {
		if f.Name == "startDate" || f.Name == "endDate" {
			if f.ValueType != "date" {
				t.Errorf("%s ValueType = %q, want date", f.Name, f.ValueType)
			}
			found[f.Name] = true
		}
	}
	if !found["startDate"] || !found["endDate"] {
		t.Errorf("completion fields missing: %v", found)
	}
}
