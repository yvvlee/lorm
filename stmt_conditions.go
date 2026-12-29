package lorm

import (
	"cmp"
	"time"

	"github.com/yvvlee/lorm/builder"
)

// orderedConditionValue mirrors builder comparison values without string conversion.
type orderedConditionValue interface {
	cmp.Ordered | time.Time
}

// And adds one grouped WHERE condition using builder.And.
// Parameters: predicates are combined in order, including builder.And's empty-group semantics.
// Returns: the statement for chaining.
// Throws: none. Construction errors surface on execution or ToSql.
func (s *SelectStmt[T]) And(predicates ...builder.Sqlizer) *SelectStmt[T] {
	return s.Where(builder.And(predicates))
}

// Eq adds an AND condition using the same semantics as Where(builder.Eq).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) Eq(field string, value any) *SelectStmt[T] {
	return s.Where(builder.Eq{field: value})
}

// NotEq adds an AND condition using the same semantics as Where(builder.NotEq).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) NotEq(field string, value any) *SelectStmt[T] {
	return s.Where(builder.NotEq{field: value})
}

// Gt adds an AND condition using the same semantics as Where(builder.Gt).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) Gt[V orderedConditionValue](field string, value V) *SelectStmt[T] {
	return s.Where(builder.Gt(field, value))
}

// Gte adds an AND condition using the same semantics as Where(builder.Gte).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) Gte[V orderedConditionValue](field string, value V) *SelectStmt[T] {
	return s.Where(builder.Gte(field, value))
}

// Lt adds an AND condition using the same semantics as Where(builder.Lt).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) Lt[V orderedConditionValue](field string, value V) *SelectStmt[T] {
	return s.Where(builder.Lt(field, value))
}

// Lte adds an AND condition using the same semantics as Where(builder.Lte).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) Lte[V orderedConditionValue](field string, value V) *SelectStmt[T] {
	return s.Where(builder.Lte(field, value))
}

// In adds an AND condition using the same semantics as Where(builder.In).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) In[V any](field string, values []V) *SelectStmt[T] {
	return s.Where(builder.In(field, values))
}

// NotIn adds an AND condition using the same semantics as Where(builder.NotIn).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) NotIn[V any](field string, values []V) *SelectStmt[T] {
	return s.Where(builder.NotIn(field, values))
}

// Like adds an AND condition using the same semantics as Where(builder.Like).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) Like(field, value string) *SelectStmt[T] {
	return s.Where(builder.Like(field, value))
}

// NotLike adds an AND condition using the same semantics as Where(builder.NotLike).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) NotLike(field, value string) *SelectStmt[T] {
	return s.Where(builder.NotLike(field, value))
}

// IsNull adds an AND condition using the same semantics as Where(builder.IsNull).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) IsNull(field string) *SelectStmt[T] {
	return s.Where(builder.IsNull(field))
}

// IsNotNull adds an AND condition using the same semantics as Where(builder.IsNotNull).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) IsNotNull(field string) *SelectStmt[T] {
	return s.Where(builder.IsNotNull(field))
}

// Between adds an AND condition using the same semantics as Where(builder.Between).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *SelectStmt[T]) Between[V orderedConditionValue](field string, start, end V) *SelectStmt[T] {
	return s.Where(builder.Between(field, start, end))
}

// And adds one grouped WHERE condition using builder.And.
// Parameters: predicates are combined in order, including builder.And's empty-group semantics.
// Returns: the statement for chaining.
// Throws: none. Construction errors surface on execution or ToSql.
func (s *UpdateStmt[T]) And(predicates ...builder.Sqlizer) *UpdateStmt[T] {
	return s.Where(builder.And(predicates))
}

// Eq adds an AND condition using the same semantics as Where(builder.Eq).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) Eq(field string, value any) *UpdateStmt[T] {
	return s.Where(builder.Eq{field: value})
}

// NotEq adds an AND condition using the same semantics as Where(builder.NotEq).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) NotEq(field string, value any) *UpdateStmt[T] {
	return s.Where(builder.NotEq{field: value})
}

// Gt adds an AND condition using the same semantics as Where(builder.Gt).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) Gt[V orderedConditionValue](field string, value V) *UpdateStmt[T] {
	return s.Where(builder.Gt(field, value))
}

// Gte adds an AND condition using the same semantics as Where(builder.Gte).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) Gte[V orderedConditionValue](field string, value V) *UpdateStmt[T] {
	return s.Where(builder.Gte(field, value))
}

// Lt adds an AND condition using the same semantics as Where(builder.Lt).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) Lt[V orderedConditionValue](field string, value V) *UpdateStmt[T] {
	return s.Where(builder.Lt(field, value))
}

// Lte adds an AND condition using the same semantics as Where(builder.Lte).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) Lte[V orderedConditionValue](field string, value V) *UpdateStmt[T] {
	return s.Where(builder.Lte(field, value))
}

// In adds an AND condition using the same semantics as Where(builder.In).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) In[V any](field string, values []V) *UpdateStmt[T] {
	return s.Where(builder.In(field, values))
}

// NotIn adds an AND condition using the same semantics as Where(builder.NotIn).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) NotIn[V any](field string, values []V) *UpdateStmt[T] {
	return s.Where(builder.NotIn(field, values))
}

// Like adds an AND condition using the same semantics as Where(builder.Like).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) Like(field, value string) *UpdateStmt[T] {
	return s.Where(builder.Like(field, value))
}

// NotLike adds an AND condition using the same semantics as Where(builder.NotLike).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) NotLike(field, value string) *UpdateStmt[T] {
	return s.Where(builder.NotLike(field, value))
}

// IsNull adds an AND condition using the same semantics as Where(builder.IsNull).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) IsNull(field string) *UpdateStmt[T] {
	return s.Where(builder.IsNull(field))
}

// IsNotNull adds an AND condition using the same semantics as Where(builder.IsNotNull).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) IsNotNull(field string) *UpdateStmt[T] {
	return s.Where(builder.IsNotNull(field))
}

// Between adds an AND condition using the same semantics as Where(builder.Between).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *UpdateStmt[T]) Between[V orderedConditionValue](field string, start, end V) *UpdateStmt[T] {
	return s.Where(builder.Between(field, start, end))
}

// And adds one grouped WHERE condition using builder.And.
// Parameters: predicates are combined in order, including builder.And's empty-group semantics.
// Returns: the statement for chaining.
// Throws: none. Construction errors surface on execution or ToSql.
func (s *DeleteStmt[T]) And(predicates ...builder.Sqlizer) *DeleteStmt[T] {
	return s.Where(builder.And(predicates))
}

// Eq adds an AND condition using the same semantics as Where(builder.Eq).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) Eq(field string, value any) *DeleteStmt[T] {
	return s.Where(builder.Eq{field: value})
}

// NotEq adds an AND condition using the same semantics as Where(builder.NotEq).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) NotEq(field string, value any) *DeleteStmt[T] {
	return s.Where(builder.NotEq{field: value})
}

// Gt adds an AND condition using the same semantics as Where(builder.Gt).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) Gt[V orderedConditionValue](field string, value V) *DeleteStmt[T] {
	return s.Where(builder.Gt(field, value))
}

// Gte adds an AND condition using the same semantics as Where(builder.Gte).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) Gte[V orderedConditionValue](field string, value V) *DeleteStmt[T] {
	return s.Where(builder.Gte(field, value))
}

// Lt adds an AND condition using the same semantics as Where(builder.Lt).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) Lt[V orderedConditionValue](field string, value V) *DeleteStmt[T] {
	return s.Where(builder.Lt(field, value))
}

// Lte adds an AND condition using the same semantics as Where(builder.Lte).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) Lte[V orderedConditionValue](field string, value V) *DeleteStmt[T] {
	return s.Where(builder.Lte(field, value))
}

// In adds an AND condition using the same semantics as Where(builder.In).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) In[V any](field string, values []V) *DeleteStmt[T] {
	return s.Where(builder.In(field, values))
}

// NotIn adds an AND condition using the same semantics as Where(builder.NotIn).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) NotIn[V any](field string, values []V) *DeleteStmt[T] {
	return s.Where(builder.NotIn(field, values))
}

// Like adds an AND condition using the same semantics as Where(builder.Like).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) Like(field, value string) *DeleteStmt[T] {
	return s.Where(builder.Like(field, value))
}

// NotLike adds an AND condition using the same semantics as Where(builder.NotLike).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) NotLike(field, value string) *DeleteStmt[T] {
	return s.Where(builder.NotLike(field, value))
}

// IsNull adds an AND condition using the same semantics as Where(builder.IsNull).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) IsNull(field string) *DeleteStmt[T] {
	return s.Where(builder.IsNull(field))
}

// IsNotNull adds an AND condition using the same semantics as Where(builder.IsNotNull).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) IsNotNull(field string) *DeleteStmt[T] {
	return s.Where(builder.IsNotNull(field))
}

// Between adds an AND condition using the same semantics as Where(builder.Between).
// Parameters: field is an identifier; any values are bound as parameters.
// Returns: this statement for chaining; construction errors surface on execution or ToSql.
// Throws: none.
func (s *DeleteStmt[T]) Between[V orderedConditionValue](field string, start, end V) *DeleteStmt[T] {
	return s.Where(builder.Between(field, start, end))
}
