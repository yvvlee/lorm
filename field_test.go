package lorm

import (
	"database/sql/driver"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFieldStates(t *testing.T) {
	var f Field[int]
	require.True(t, f.IsUnset())
	require.Equal(t, 99, f.OrElse(99))
	arg, ok := f.SQLArg()
	require.False(t, ok)
	require.Nil(t, arg)
	_, err := f.Value()
	require.ErrorIs(t, err, ErrFieldUnset)
	f.Set(0)
	arg, ok = f.SQLArg()
	require.True(t, ok)
	require.Equal(t, 0, arg)
	require.Equal(t, 0, f.OrElse(99))
	value, err := f.Value()
	require.NoError(t, err)
	require.Equal(t, int64(0), value)
	f.SetNull()
	require.True(t, f.IsSet())
	require.True(t, f.IsNull())
	arg, ok = f.SQLArg()
	require.True(t, ok)
	require.Nil(t, arg)
	value, err = f.Value()
	require.NoError(t, err)
	require.Nil(t, value)
	f.Reset()
	require.Equal(t, Unset[int](), f)
}

func TestFieldScan(t *testing.T) {
	f := Value(12)
	require.Error(t, f.Scan("bad"))
	require.Equal(t, Value(12), f)
	require.NoError(t, f.Scan([]byte("0")))
	require.Equal(t, Value(0), f)
	require.NoError(t, f.Scan(nil))
	require.True(t, f.IsNull())
	data := []byte("abc")
	var b Field[[]byte]
	require.NoError(t, b.Scan(data))
	data[0] = 'z'
	v, ok := b.Get()
	require.True(t, ok)
	require.Equal(t, []byte("abc"), v)
}

func TestFieldJSON(t *testing.T) {
	type request struct {
		Age Field[int] `json:"age,omitzero"`
	}
	for _, input := range []string{`{}`, `{"age":0}`, `{"age":null}`, `{"age":18}`} {
		var r request
		require.NoError(t, json.Unmarshal([]byte(input), &r))
		output, err := json.Marshal(r)
		require.NoError(t, err)
		require.JSONEq(t, input, string(output))
	}
	var doc Field[map[string]int]
	scan := doc.JSONScanner()
	require.NoError(t, scan.Scan("null"))
	require.True(t, doc.HasValue())
	arg, ok := doc.JSONArg()
	require.True(t, ok)
	data, err := arg.(driver.Valuer).Value()
	require.NoError(t, err)
	require.Equal(t, []byte("null"), data)
	require.NoError(t, scan.Scan(nil))
	require.True(t, doc.IsNull())
	require.Error(t, scan.Scan("{"))
	require.True(t, doc.IsNull())
}

func BenchmarkFieldSQLArg(b *testing.B) {
	f := Value(1234)
	for b.Loop() {
		arg, ok := f.SQLArg()
		if !ok || arg != 1234 {
			b.Fatal(arg)
		}
	}
}

func BenchmarkFieldValuer(b *testing.B) {
	f := Value(1234)
	for b.Loop() {
		arg, err := f.Value()
		if err != nil || arg != int64(1234) {
			b.Fatal(arg, err)
		}
	}
}
