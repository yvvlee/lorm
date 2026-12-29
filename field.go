package lorm

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"errors"
)

// ErrFieldUnset signals that a placeholder cannot omit its SQL column.
var ErrFieldUnset = errors.New("lorm: cannot bind an unset field")

type fieldState uint8

const (
	fieldUnset fieldState = iota
	fieldNull
	fieldValue
)

// Field distinguishes an omitted column (the zero value) from SQL NULL and a concrete value.
type Field[V any] struct {
	state fieldState
	value V
}

// Value preserves explicit Go zero values.
// Parameters: v is the supplied value.
// Returns: a present field.
// Throws: none.
func Value[V any](v V) Field[V] {
	return Field[V]{
		state: fieldValue,
		value: v,
	}
}

// Null requests SQL NULL.
// Parameters: none.
// Returns: an explicitly null field.
// Throws: none.
func Null[V any]() Field[V] { return Field[V]{state: fieldNull} }

// Unset omits a column from generated writes.
// Parameters: none.
// Returns: a zero field.
// Throws: none.
func Unset[V any]() Field[V] { return Field[V]{} }

// IsSet includes explicit NULL.
// Parameters: none.
// Returns: whether a write was requested.
// Throws: none.
func (f Field[V]) IsSet() bool { return f.state != fieldUnset }

// IsUnset reports omission.
// Parameters: none.
// Returns: whether the column is absent.
// Throws: none.
func (f Field[V]) IsUnset() bool { return f.state == fieldUnset }

// IsZero supports JSON omitzero without losing explicit NULL.
// Parameters: none.
// Returns: whether the field is unset.
// Throws: none.
func (f Field[V]) IsZero() bool { return f.IsUnset() }

// IsNull checks for explicit NULL.
// Parameters: none.
// Returns: whether SQL NULL was requested.
// Throws: none.
func (f Field[V]) IsNull() bool { return f.state == fieldNull }

// HasValue includes explicit zero values.
// Parameters: none.
// Returns: whether a concrete value is present.
// Throws: none.
func (f Field[V]) HasValue() bool { return f.state == fieldValue }

// Get exposes the stored value.
// Parameters: none.
// Returns: the value and whether it is present.
// Throws: none.
func (f Field[V]) Get() (V, bool) { return f.value, f.HasValue() }

// OrElse reads a field with a caller-supplied default.
// Parameters: other is used for NULL and unset.
// Returns: the stored value or other.
// Throws: none.
func (f Field[V]) OrElse(other V) V {
	if f.HasValue() {
		return f.value
	}
	return other
}

// Set replaces the previous state.
// Parameters: v is the new value.
// Returns: none.
// Throws: none.
func (f *Field[V]) Set(v V) { *f = Value(v) }

// SetNull releases the previous value and requests SQL NULL.
// Parameters: none.
// Returns: none.
// Throws: none.
func (f *Field[V]) SetNull() { *f = Null[V]() }

// Reset releases the previous value and omits the column.
// Parameters: none.
// Returns: none.
// Throws: none.
func (f *Field[V]) Reset() { *f = Unset[V]() }

// SQLArg preserves driver-specific values until binding.
// Parameters: none.
// Returns: the raw argument and whether to include the column.
// Throws: none.
func (f Field[V]) SQLArg() (any, bool) {
	if !f.HasValue() {
		return nil, f.IsSet()
	}
	return f.value, true
}

// Value implements driver.Valuer for statements with fixed placeholders.
// Parameters: none.
// Returns: a driver value, ErrFieldUnset or a conversion error.
// Throws: none.
func (f Field[V]) Value() (driver.Value, error) {
	arg, ok := f.SQLArg()
	if !ok {
		return nil, ErrFieldUnset
	}
	return driver.DefaultParameterConverter.ConvertValue(arg)
}

// Scan commits only successful conversions.
// Parameters: src is a database/sql value.
// Returns: the conversion error, if any.
// Throws: none.
func (f *Field[V]) Scan(src any) error {
	var v sql.Null[V]
	if err := v.Scan(src); err != nil {
		return err
	}
	if !v.Valid {
		f.SetNull()
		return nil
	}
	f.Set(v.V)
	return nil
}

// MarshalJSON encodes absent fields as null unless omitted by omitzero.
// Parameters: none.
// Returns: JSON bytes or an encoding error.
// Throws: none.
func (f Field[V]) MarshalJSON() ([]byte, error) {
	if !f.HasValue() {
		return []byte("null"), nil
	}
	return JSONMarshal(f.value)
}

// UnmarshalJSON preserves the difference between missing keys and null.
// Parameters: data is a JSON value.
// Returns: a decoding error, if any.
// Throws: none.
func (f *Field[V]) UnmarshalJSON(data []byte) error {
	if bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		f.SetNull()
		return nil
	}
	return f.decodeJSON(data)
}

func (f *Field[V]) decodeJSON(data []byte) error {
	var v V
	if err := JSONUnmarshal(data, &v); err != nil {
		return err
	}
	f.Set(v)
	return nil
}

type jsonColumnScanner[V any] struct{ field *Field[V] }

// JSONScanner keeps SQL NULL distinct from a stored JSON document containing null.
// Parameters: none.
// Returns: a scanner for generated JSON columns.
// Throws: none.
func (f *Field[V]) JSONScanner() sql.Scanner { return jsonColumnScanner[V]{field: f} }

func (s jsonColumnScanner[V]) Scan(src any) error {
	switch v := src.(type) {
	case nil:
		s.field.SetNull()
		return nil
	case string:
		return s.field.decodeJSON([]byte(v))
	case []byte:
		return s.field.decodeJSON(v)
	default:
		return errors.New("lorm: expected a JSON string or bytes")
	}
}

// JSONArg delays JSON encoding until the driver binds the argument.
// Parameters: none.
// Returns: a JSON wrapper or nil and whether to include the column.
// Throws: none.
func (f Field[V]) JSONArg() (any, bool) {
	if !f.HasValue() {
		return nil, f.IsSet()
	}
	return NewJSONFieldWrapper(&f.value), true
}
