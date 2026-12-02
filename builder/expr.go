package builder

import (
	"bytes"
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/samber/lo"
)

const (
	// Portable true/false literals.
	sqlTrue  = "(1=1)"
	sqlFalse = "(1=0)"
)

type expr struct {
	sql  string
	args []any
}

// FieldExpression is a structured field predicate whose identifier can be
// rewritten by callers before SQL generation.
type FieldExpression interface {
	Sqlizer
	FieldName() string
	WithFieldName(field string) Sqlizer
}

type fieldExpr struct {
	field  string
	suffix string
	args   []any
}

func (e fieldExpr) ToSql() (sql string, args []any, err error) {
	return e.field + e.suffix, e.args, nil
}

func (e fieldExpr) FieldName() string {
	return e.field
}

func (e fieldExpr) WithFieldName(field string) Sqlizer {
	e.field = field
	return e
}

// Expr builds an expression from a SQL fragment and arguments.
//
// Ex:
//
//	Expr("FROM_UNIXTIME(?)", t)
func Expr(sql string, args ...any) Sqlizer {
	return expr{sql: sql, args: args}
}

func (e expr) ToSql() (sql string, args []any, err error) {
	simple := true
	for _, arg := range e.args {
		if _, ok := arg.(Sqlizer); ok {
			simple = false
		}
	}
	if simple {
		return e.sql, e.args, nil
	}

	buf := &bytes.Buffer{}
	ap := e.args
	sp := e.sql

	var isql string
	var iargs []any

	for err == nil && len(ap) > 0 && len(sp) > 0 {
		i := strings.Index(sp, "?")
		if i < 0 {
			// no more placeholders
			break
		}
		if len(sp) > i+1 && sp[i+1:i+2] == "?" {
			// escaped "??"; append it and step past
			buf.WriteString(sp[:i+2])
			sp = sp[i+2:]
			continue
		}

		if as, ok := ap[0].(Sqlizer); ok {
			// sqlizer argument; expand it and append the result
			isql, iargs, err = as.ToSql()
			buf.WriteString(sp[:i])
			buf.WriteString(isql)
			args = append(args, iargs...)
		} else {
			// normal argument; append it and the placeholderFormat
			buf.WriteString(sp[:i+1])
			args = append(args, ap[0])
		}

		// step past the argument and placeholderFormat
		ap = ap[1:]
		sp = sp[i+1:]
	}

	// append the remaining sql and arguments
	buf.WriteString(sp)
	return buf.String(), append(args, ap...), err
}

type concatExpr []any

func (ce concatExpr) ToSql() (sql string, args []any, err error) {
	for _, part := range ce {
		switch p := part.(type) {
		case string:
			sql += p
		case Sqlizer:
			pSql, pArgs, err := p.ToSql()
			if err != nil {
				return "", nil, err
			}
			sql += pSql
			args = append(args, pArgs...)
		default:
			return "", nil, fmt.Errorf("%#v is not a string or Sqlizer", part)
		}
	}
	return
}

// ConcatExpr builds an expression by concatenating strings and other expressions.
//
// Ex:
//
//	name_expr := Expr("CONCAT(?, ' ', ?)", firstName, lastName)
//	ConcatExpr("COALESCE(full_name,", name_expr, ")")
func ConcatExpr(parts ...any) Sqlizer {
	return concatExpr(parts)
}

// aliasExpr helps to alias part of SQL query generated with underlying "expr"
type aliasExpr struct {
	expr  Sqlizer
	alias string
}

// Alias allows to define alias for column in SelectBuilder. Useful when column is
// defined as complex expression like IF or CASE
// Ex:
//
//	.AddColumn(Alias(caseStmt, "case_column"))
func Alias(expr Sqlizer, alias string) Sqlizer {
	return aliasExpr{expr, alias}
}

func (e aliasExpr) ToSql() (sql string, args []any, err error) {
	sql, args, err = requiredSQL(e.expr)
	if err == nil {
		sql = fmt.Sprintf("(%s) AS %s", sql, e.alias)
	}
	return
}

// Eq is syntactic sugar for use with Where/Having/Set methods.
//
// Each entry renders as "<key> = ?" and the value is passed as one bound
// argument. Eq does not special-case nil into IS NULL, dereference pointers,
// call driver.Valuer, or expand slices/arrays into IN (...). Use IsNull,
// IsNotNull, In, or NotIn explicitly when you need those predicate forms.
type Eq map[string]any

func (eq Eq) toSQL(useNotOpr bool) (sql string, args []any, err error) {
	if len(eq) == 0 {
		// Empty Sql{} evaluates to true.
		sql = sqlTrue
		return
	}

	equalOpr := " = "
	if useNotOpr {
		equalOpr = " <> "
	}
	keys := lo.Keys(eq)
	slices.Sort(keys)

	size := (len(keys)-1)*len(" AND ") + len(keys)*(len(equalOpr)+1)
	for _, key := range keys {
		size += len(key)
	}
	var result strings.Builder
	result.Grow(size)
	args = make([]any, 0, len(keys))
	for i, key := range keys {
		if i > 0 {
			result.WriteString(" AND ")
		}
		value := eq[key]
		if expression, ok := value.(Sqlizer); ok {
			value, err = equalityValue(expression)
			if err != nil {
				return "", nil, err
			}
			// Preserve Expr expansion, including placeholders in expression keys.
			partSQL, partArgs, err := Expr(key+equalOpr+"?", value).ToSql()
			if err != nil {
				return "", nil, err
			}
			result.WriteString(partSQL)
			args = append(args, partArgs...)
			continue
		}
		result.WriteString(key)
		result.WriteString(equalOpr)
		result.WriteByte('?')
		args = append(args, value)
	}
	if len(args) == 0 {
		args = nil
	}
	return result.String(), args, nil
}

func (eq Eq) ToSql() (sql string, args []any, err error) {
	return eq.toSQL(false)
}

// NotEq is syntactic sugar for use with Where/Having/Set methods.
//
// Each entry renders as "<key> <> ?" and the value is passed as one bound
// argument. NotEq does not special-case nil into IS NOT NULL, dereference
// pointers, call driver.Valuer, or expand slices/arrays into NOT IN (...).
// Use IsNull, IsNotNull, In, or NotIn explicitly when you need those predicate
// forms.
// Ex:
//
//	.Where(NotEq{"id": 1}) == "id <> 1"
type NotEq Eq

func (neq NotEq) ToSql() (sql string, args []any, err error) {
	return Eq(neq).toSQL(true)
}

// In builds a field IN (...) predicate.
//
// An empty slice becomes a portable false expression because SQL does not allow IN ().
func In[T any](field string, val []T) Sqlizer {
	if len(val) == 0 {
		return expr{sql: sqlFalse, args: []any{}}
	}
	s := lo.Map(val, func(item T, index int) any {
		return any(item)
	})
	return fieldExpr{field: field, suffix: fmt.Sprintf(" IN (%s)", Placeholders(len(val))), args: s}
}

// NotIn builds a field NOT IN (...) predicate.
//
// An empty slice becomes a portable true expression because SQL does not allow NOT IN ().
func NotIn[T any](field string, val []T) Sqlizer {
	if len(val) == 0 {
		return expr{sql: sqlTrue, args: []any{}}
	}
	s := lo.Map(val, func(item T, index int) any {
		return any(item)
	})
	return fieldExpr{field: field, suffix: fmt.Sprintf(" NOT IN (%s)", Placeholders(len(val))), args: s}
}

// Any builds a PostgreSQL field = ANY(?) predicate.
//
// The slice is passed to the driver as one argument. The configured PostgreSQL
// driver must encode it as a PostgreSQL array. Unlike In, an empty slice remains
// a bound argument so PostgreSQL can evaluate it as an empty array.
func Any[T any](field string, val []T) Sqlizer {
	return fieldExpr{field: field, suffix: " = ANY(?)", args: []any{val}}
}

// NotAny builds a PostgreSQL field <> ALL(?) predicate.
//
// It is the SQL three-valued-logic equivalent of NOT (field = ANY(?)). The
// slice is passed to the driver as one PostgreSQL array argument.
func NotAny[T any](field string, val []T) Sqlizer {
	return fieldExpr{field: field, suffix: " <> ALL(?)", args: []any{val}}
}

// Like is syntactic sugar for use with LIKE conditions.
// Ex:
//
//	.Where(Like("name", "%irrel"))
func Like(field, value string) Sqlizer {
	return fieldExpr{field: field, suffix: " LIKE ?", args: []any{value}}
}

// NotLike is syntactic sugar for use with LIKE conditions.
// Ex:
//
//	.Where(NotLike("name": "%irrel"))
func NotLike(field, value string) Sqlizer {
	return fieldExpr{field: field, suffix: " NOT LIKE ?", args: []any{value}}
}

// ILike is syntactic sugar for use with ILIKE conditions.
// Ex:
//
//	.Where(ILike("name", "sq%"))
func ILike(field, value string) Sqlizer {
	return fieldExpr{field: field, suffix: " ILIKE ?", args: []any{value}}
}

// NotILike is syntactic sugar for use with ILIKE conditions.
// Ex:
//
//	.Where(NotILike("name", "sq%"))
func NotILike(field, value string) Sqlizer {
	return fieldExpr{field: field, suffix: " NOT ILIKE ?", args: []any{value}}
}

// IsNull builds a field IS NULL predicate.
//
// Use this instead of Eq{field: nil} when you need SQL NULL semantics.
func IsNull(field string) Sqlizer {
	return fieldExpr{field: field, suffix: " IS NULL"}
}

// IsNotNull builds a field IS NOT NULL predicate.
//
// Use this instead of NotEq{field: nil} when you need SQL NULL semantics.
func IsNotNull(field string) Sqlizer {
	return fieldExpr{field: field, suffix: " IS NOT NULL"}
}

// orderedValue includes timestamps without converting them to strings.
type orderedValue interface {
	cmp.Ordered | time.Time
}

// Lt is syntactic sugar for use with Where/Having/Set methods.
// Ex:
//
//	.Where(Lt("id", 1))
func Lt[T orderedValue](field string, value T) Sqlizer {
	return fieldExpr{field: field, suffix: " < ?", args: []any{value}}
}

// Lte is syntactic sugar for use with Where/Having/Set methods.
// Ex:
//
//	.Where(Lte("id", 1)) == "id <= 1"
func Lte[T orderedValue](field string, value T) Sqlizer {
	return fieldExpr{field: field, suffix: " <= ?", args: []any{value}}
}

// Gt is syntactic sugar for use with Where/Having/Set methods.
// Ex:
//
//	.Where(Gt("id", 1)) == "id > 1"
func Gt[T orderedValue](field string, value T) Sqlizer {
	return fieldExpr{field: field, suffix: " > ?", args: []any{value}}
}

// Gte is syntactic sugar for use with Where/Having/Set methods.
// Ex:
//
//	.Where(Gte("id", 1)) == "id >= 1"
func Gte[T orderedValue](field string, value T) Sqlizer {
	return fieldExpr{field: field, suffix: " >= ?", args: []any{value}}
}

// Between builds a field BETWEEN ? AND ? predicate.
func Between[T orderedValue](field string, start, end T) Sqlizer {
	return fieldExpr{field: field, suffix: " BETWEEN ? AND ?", args: []any{start, end}}
}

// And joins predicates with AND and wraps the result in parentheses.
// Nil predicates and empty Or groups are skipped. An empty And is true.
type And []Sqlizer

func (a And) ToSql() (string, []any, error) {
	condition, err := buildCondition(a)
	return condition.sql, condition.args, err
}

// Or joins predicates with OR and wraps the result in parentheses.
// Nil predicates and empty groups are skipped. If nothing remains, Or emits no SQL.
// A group containing only false predicates remains false.
type Or []Sqlizer

func (o Or) ToSql() (string, []any, error) {
	condition, err := buildConditions(o, true, true)
	return condition.sql, condition.args, err
}

func equalityValue(expression Sqlizer) (Sqlizer, error) {
	rendered, values, err := requiredSQL(expression)
	if err != nil {
		return nil, err
	}
	if _, subquery := expression.(*SelectBuilder); subquery {
		rendered = "(" + rendered + ")"
	}
	return renderedExpression{
		sql:  rendered,
		args: values,
	}, nil
}

// renderedExpression preserves the SQL and arguments already rendered by a child.
// Reusing Expr here would interpret child placeholders and Sqlizer arguments again.
type renderedExpression struct {
	sql  string
	args []any
}

// ToSql returns an already rendered child expression without expanding it again.
// Parameters: none.
// Returns: the original SQL and bound arguments, with no error.
// Throws: none.
func (expression renderedExpression) ToSql() (string, []any, error) {
	return expression.sql, expression.args, nil
}
