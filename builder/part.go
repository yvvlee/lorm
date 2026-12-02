package builder

import (
	"fmt"
	"io"
	"strings"
)

type part struct {
	pred any
	args []any
}

func newPart(pred any, args ...any) Sqlizer {
	return &part{pred, args}
}

func (p part) ToSql() (sql string, args []any, err error) {
	switch pred := p.pred.(type) {
	case nil:
		// no-op
	case Sqlizer:
		sql, args, err = pred.ToSql()
	case string:
		sql = pred
		args = p.args
	default:
		err = fmt.Errorf("expected string or Sqlizer, not %T", pred)
	}
	return
}

func appendToSql(parts []Sqlizer, w io.Writer, sep string, args []any) ([]any, error) {
	written := 0
	for _, p := range parts {
		if fragment, ok := p.(*part); ok && fragment.pred == nil {
			continue
		}
		if where, ok := p.(*wherePart); ok && where.pred == nil {
			continue
		}
		partSql, partArgs, err := requiredSQL(p)
		if err != nil {
			return nil, err
		}

		if written > 0 {
			_, err := io.WriteString(w, sep)
			if err != nil {
				return nil, err
			}
		}

		_, err = io.WriteString(w, partSql)
		if err != nil {
			return nil, err
		}
		args = append(args, partArgs...)
		written++
	}
	return args, nil
}

// requiredSQL validates required SQL fragments at the rendering boundary.
func requiredSQL(expr Sqlizer) (string, []any, error) {
	if expr == nil {
		return "", nil, fmt.Errorf("SQL expression must not be nil")
	}
	sql, args, err := expr.ToSql()
	if err != nil {
		return "", nil, err
	}
	if strings.TrimSpace(sql) == "" {
		return "", nil, fmt.Errorf("SQL expression must not be empty")
	}
	return sql, args, nil
}

func validateSQLNames(groups ...[]string) error {
	for _, group := range groups {
		if err := validateSQLNameList(group); err != nil {
			return err
		}
	}
	return nil
}

func validateSQLNameList(names []string) error {
	for _, name := range names {
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("SQL clause item must not be empty")
		}
	}
	return nil
}
