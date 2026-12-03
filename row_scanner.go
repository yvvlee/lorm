package lorm

import (
	"database/sql"
	"database/sql/driver"
	"fmt"
	"strconv"
	"time"
)

// A scanner belongs to one result set. Reusing its cells avoids per-row wrapper
// allocations without sharing mutable state between queries.
type reusableRowAdapter struct {
	row   RowScanner
	cells []scalarScanCell
	args  []any
}

type scalarScanCell struct {
	dest    any
	text    sql.NullString
	integer sql.NullInt64
	clock   sql.NullTime
}

// Scan rebinds destinations while reusing the per-query scanner storage.
// Parameters: dest contains the original generated field pointers.
// Returns: the underlying scan or conversion error.
// Throws: none.
func (r *reusableRowAdapter) Scan(dest ...any) error {
	if len(r.cells) != len(dest) {
		r.cells = make([]scalarScanCell, len(dest))
		r.args = make([]any, len(dest))
	}
	for i, d := range dest {
		r.bind(i, d)
	}
	return r.row.Scan(r.args...)
}

func (r *reusableRowAdapter) bind(i int, d any) {
	r.cells[i].dest = nil
	r.args[i] = d
	if _, ok := d.(sql.Scanner); ok {
		return
	}
	switch value := d.(type) {
	case *int64:
		if value == nil {
			return
		}
	case *int:
		if value == nil {
			return
		}
	case *string:
		if value == nil {
			return
		}
	case *bool:
		if value == nil {
			return
		}
	case *time.Time:
		if value == nil {
			return
		}
	case **int:
		if value == nil {
			return
		}
	case **string:
		if value == nil {
			return
		}
	case **bool:
		if value == nil {
			return
		}
	default:
		return
	}
	r.cells[i].dest = d
	r.args[i] = &r.cells[i]
}

// Scan exposes sql.Scanner so pgx can finish destination classification early.
// Parameters: src is a database value.
// Returns: a conversion error, preserving column-by-column assignment order.
// Throws: none.
func (c *scalarScanCell) Scan(src any) error {
	switch d := c.dest.(type) {
	case *string:
		return c.scanAdapterString(d, src)
	case **string:
		return c.scanAdapterStringPointer(d, src)
	case *int:
		return c.scanAdapterInt(d, src)
	case **int:
		return c.scanAdapterIntPointer(d, src)
	case *int64:
		return c.scanAdapterInt64(d, src)
	case *bool:
		return c.scanAdapterBool(d, src)
	case **bool:
		return c.scanAdapterBoolPointer(d, src)
	case *time.Time:
		return c.scanAdapterTime(d, src)
	}
	return fmt.Errorf("unexpected adapted destination %T", c.dest)
}

func rejectScalarNULL(src any) error {
	if src == nil {
		return fmt.Errorf("cannot scan NULL into non-nullable scalar")
	}
	return nil
}

func (c *scalarScanCell) scanAdapterString(d *string, src any) error {
	switch value := src.(type) {
	case string:
		*d = value
		return nil
	case []byte:
		*d = string(value)
		return nil
	}
	if err := rejectScalarNULL(src); err != nil {
		return err
	}
	v := &c.text
	if err := v.Scan(src); err != nil {
		return err
	}
	*d = v.String
	return nil
}
func (c *scalarScanCell) scanAdapterStringPointer(d **string, src any) error {
	if src == nil {
		*d = nil
		return nil
	}
	// Match database/sql: allocate the pointee before attempting conversion.
	*d = new(string)
	return c.scanAdapterString(*d, src)
}

func (c *scalarScanCell) scanAdapterInt64(d *int64, src any) error {
	switch value := src.(type) {
	case int64:
		*d = value
		return nil
	case []byte:
		parsed, err := strconv.ParseInt(string(value), 10, 64)
		if err != nil {
			return err
		}
		*d = parsed
		return nil
	}
	if err := rejectScalarNULL(src); err != nil {
		return err
	}
	v := &c.integer
	if err := v.Scan(src); err != nil {
		return err
	}
	*d = v.Int64
	return nil
}
func (c *scalarScanCell) scanAdapterInt(d *int, src any) error {
	var value int64
	if err := c.scanAdapterInt64(&value, src); err != nil {
		return err
	}
	if int64(int(value)) != value {
		return fmt.Errorf("int overflow: %d", value)
	}
	*d = int(value)
	return nil
}
func (c *scalarScanCell) scanAdapterIntPointer(d **int, src any) error {
	if src == nil {
		*d = nil
		return nil
	}
	// Match database/sql: allocate the pointee before attempting conversion.
	*d = new(int)
	return c.scanAdapterInt(*d, src)
}
func (c *scalarScanCell) scanAdapterBool(d *bool, src any) error {
	if value, ok := src.(bool); ok {
		*d = value
		return nil
	}
	value, err := driver.Bool.ConvertValue(src)
	if err != nil {
		return err
	}
	*d = value.(bool)
	return nil
}
func (c *scalarScanCell) scanAdapterBoolPointer(d **bool, src any) error {
	if src == nil {
		*d = nil
		return nil
	}
	// Match database/sql: allocate the pointee before attempting conversion.
	*d = new(bool)
	return c.scanAdapterBool(*d, src)
}

func (c *scalarScanCell) scanAdapterTime(d *time.Time, src any) error {
	if value, ok := src.(time.Time); ok {
		*d = value
		return nil
	}
	if err := rejectScalarNULL(src); err != nil {
		return err
	}
	v := &c.clock
	if err := v.Scan(src); err != nil {
		return err
	}
	*d = v.Time
	return nil
}
