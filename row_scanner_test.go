package lorm

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRowAdapterMatchesSQLConversions(t *testing.T) {
	values := []driver.Value{nil, int64(0), int64(-1), int64(9223372036854775807), true, false, float64(1.5), "hello", "123", []byte("123"), []byte("-1"), []byte("9223372036854775808"), []byte("true"), []byte(nil), time.Unix(1700000000, 0).UTC()}
	for _, kind := range []string{"int", "int64", "string", "bool", "time", "int_ptr", "string_ptr", "bool_ptr"} {
		compareConversionSources(t, kind, values)
	}
}

func compareConversionSources(t *testing.T, kind string, values []driver.Value) {
	t.Helper()
	for i, value := range values {
		t.Run(fmt.Sprintf("%s/%d", kind, i), func(t *testing.T) { compareSQLConversion(t, kind, value) })
	}
}

func compareSQLConversion(t *testing.T, kind string, value driver.Value) {
	expected := newScalarDestination(kind)
	actual := newScalarDestination(kind)
	originalErr := scanReplayValue(t, value, expected, false)
	adaptedErr := scanReplayValue(t, value, actual, true)
	if (originalErr == nil) != (adaptedErr == nil) {
		t.Fatalf("error mismatch: original=%v adapted=%v", originalErr, adaptedErr)
	}
	if !reflect.DeepEqual(expected, actual) {
		t.Fatalf("value mismatch: original=%v adapted=%v", reflect.ValueOf(expected).Elem(), reflect.ValueOf(actual).Elem())
	}
}

func newScalarDestination(kind string) any {
	switch kind {
	case "int":
		return new(int)
	case "int64":
		return new(int64)
	case "string":
		return new(string)
	case "bool":
		return new(bool)
	case "time":
		return new(time.Time)
	case "int_ptr":
		return new(*int)
	case "string_ptr":
		return new(*string)
	case "bool_ptr":
		return new(*bool)
	}
	panic("unknown test destination")
}

func scanReplayValue(t *testing.T, value driver.Value, dest any, adapt bool) error {
	t.Helper()
	recorder := newScriptedQueryRecorder()
	recorder.QueueQueryRows([]string{"value"}, []driver.Value{value})
	db, err := openScriptedQueryDB(t, recorder)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	rows, err := db.Query("SELECT value")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	if !rows.Next() {
		t.Fatal("missing test row")
	}
	if adapt {
		return (&reusableRowAdapter{row: rows}).Scan(dest)
	}
	return rows.Scan(dest)
}

func TestRowScannerPointersRemainIndependent(t *testing.T) {
	recorder := newScriptedQueryRecorder()
	recorder.QueueQueryRows([]string{"s", "i", "b"},
		[]driver.Value{"first", int64(1), true},
		[]driver.Value{"second", int64(2), false},
		[]driver.Value{nil, nil, nil})
	db, err := openScriptedQueryDB(t, recorder)
	require.NoError(t, err)
	defer db.Close()
	rows, err := db.Query("SELECT s, i, b")
	require.NoError(t, err)
	defer rows.Close()
	adapter := reusableRowAdapter{row: rows}
	var word *string
	var number *int
	var flag *bool
	require.True(t, rows.Next())
	require.NoError(t, adapter.Scan(&word, &number, &flag))
	firstWord, firstNumber, firstFlag := word, number, flag
	require.True(t, rows.Next())
	require.NoError(t, adapter.Scan(&word, &number, &flag))
	require.Equal(t, "first", *firstWord)
	require.Equal(t, 1, *firstNumber)
	require.True(t, *firstFlag)
	require.NotSame(t, firstWord, word)
	require.NotSame(t, firstNumber, number)
	require.NotSame(t, firstFlag, flag)
	require.True(t, rows.Next())
	require.NoError(t, adapter.Scan(&word, &number, &flag))
	require.Nil(t, word)
	require.Nil(t, number)
	require.Nil(t, flag)
}

type recordingAdapterRow struct {
	dest []any
}

// Scan records destinations to check which ones retain native conversion.
// Parameters: dest contains scan destinations.
// Returns: nil.
// Throws: none.
func (r *recordingAdapterRow) Scan(dest ...any) error {
	r.dest = append([]any(nil), dest...)
	return nil
}

func TestRowScannerRebindingAndPassthrough(t *testing.T) {
	type namedInt int64
	var named namedInt
	var custom sql.NullString
	var nilString *string
	var bytes []byte
	row := new(recordingAdapterRow)
	adapter := reusableRowAdapter{row: row}
	require.NoError(t, adapter.Scan(&named, &custom, nilString, &bytes))
	require.Equal(t, []any{&named, &custom, nilString, &bytes}, row.dest)
	var value int
	require.NoError(t, adapter.Scan(&value))
	cell := row.dest[0].(sql.Scanner)
	require.NoError(t, cell.Scan(int64(42)))
	var word string
	require.NoError(t, adapter.Scan(&word))
	require.Same(t, cell, row.dest[0])
	require.NoError(t, cell.Scan([]byte("rebound")))
	require.Equal(t, 42, value)
	require.Equal(t, "rebound", word)
}

func TestRowScannerStopsAtConversionError(t *testing.T) {
	recorder := newScriptedQueryRecorder()
	recorder.QueueQueryRows([]string{"a", "b", "c"}, []driver.Value{"assigned", "invalid", "later"})
	db, err := openScriptedQueryDB(t, recorder)
	require.NoError(t, err)
	defer db.Close()
	rows, err := db.Query("SELECT a, b, c")
	require.NoError(t, err)
	defer rows.Close()
	require.True(t, rows.Next())
	first, last, number := "before", "unchanged", 12
	adapter := reusableRowAdapter{row: rows}
	err = adapter.Scan(&first, &number, &last)
	require.ErrorContains(t, err, `column index 1, name "b"`)
	require.Equal(t, "assigned", first)
	require.Equal(t, 12, number)
	require.Equal(t, "unchanged", last)
}
