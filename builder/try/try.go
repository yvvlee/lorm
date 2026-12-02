package try

import (
	"cmp"
	"strings"
	"time"

	"github.com/yvvlee/lorm/builder"
)

type ordered interface {
	cmp.Ordered | ~bool
}

// Equal adds condition dbField = value if value is not nil
func Equal[T ordered](dbField string, value *T) builder.Sqlizer {
	if value == nil {
		return nil
	}
	return builder.Eq{dbField: *value}
}

// NotEqual adds condition dbField != value if value is not nil
func NotEqual[T ordered](dbField string, value *T) builder.Sqlizer {
	if value == nil {
		return nil
	}
	return builder.NotEq{dbField: *value}
}

// Gt adds condition dbField > value if value is not nil
func Gt[T cmp.Ordered](dbField string, value *T) builder.Sqlizer {
	if value == nil {
		return nil
	}
	return builder.Gt(dbField, *value)
}

// Gte adds condition dbField >= value if value is not nil
func Gte[T cmp.Ordered](dbField string, value *T) builder.Sqlizer {
	if value == nil {
		return nil
	}
	return builder.Gte(dbField, *value)
}

// Lt adds condition dbField < value if value is not nil
func Lt[T cmp.Ordered](dbField string, value *T) builder.Sqlizer {
	if value == nil {
		return nil
	}
	return builder.Lt(dbField, *value)
}

// Lte adds condition dbField <= value if value is not nil
func Lte[T cmp.Ordered](dbField string, value *T) builder.Sqlizer {
	if value == nil {
		return nil
	}
	return builder.Lte(dbField, *value)
}

// Like adds condition dbField LIKE "%${value}%" if value is not empty.
func Like(dbField, value string) builder.Sqlizer {
	if v := strings.TrimSpace(value); v != "" {
		return builder.Like(dbField, "%"+v+"%")
	}
	return nil
}

// Likes adds conditions dbField LIKE "%${value1}%" OR dbField LIKE "%${value2}%" for non-empty values.
func Likes(dbField string, values []string) builder.Sqlizer {
	var c []builder.Sqlizer
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		c = append(c, builder.Like(dbField, "%"+v+"%"))
	}
	if len(c) == 0 {
		return nil
	}
	return builder.Or(c)
}

// Range adds condition dbField >= min if min is not nil, and dbField <= max if max is not nil
func Range[T cmp.Ordered](dbField string, min, max *T) builder.Sqlizer {
	if min == nil {
		if max == nil {
			return nil
		}
		return builder.Lte(dbField, *max)
	} else {
		if max == nil {
			return builder.Gte(dbField, *min)
		}
		return builder.Between(dbField, *min, *max)
	}
}

// TimeRange adds condition dbField >= start if start is not zero, and dbField < end if end is not zero
func TimeRange(dbField string, start, end *time.Time) builder.Sqlizer {
	if start == nil || start.IsZero() {
		if end == nil || end.IsZero() {
			return nil
		} else {
			return builder.Lt(dbField, *end)
		}
	} else {
		if end == nil || end.IsZero() {
			return builder.Gte(dbField, *start)
		} else {
			return builder.And{
				builder.Gte(dbField, *start),
				builder.Lt(dbField, *end),
			}
		}
	}
}

// MultiLike adds conditions dbField1 LIKE "%${value}%" OR dbField2 LIKE "%${value}%" if value is not empty.
func MultiLike(dbFields []string, value string) builder.Sqlizer {
	v := strings.TrimSpace(value)
	if v == "" {
		return nil
	}
	var conds []builder.Sqlizer
	for _, field := range dbFields {
		if strings.TrimSpace(field) == "" {
			continue
		}
		conds = append(conds, builder.Like(field, "%"+v+"%"))
	}
	if len(conds) == 0 {
		return nil
	}
	return builder.Or(conds)
}

// In adds condition dbField IN (values) if values are not empty
func In[T any](dbField string, values *[]T) builder.Sqlizer {
	if values == nil || len(*values) == 0 {
		return nil
	}
	return builder.In(dbField, *values)
}

// NotIn adds condition dbField NOT IN (values) if values are not empty
func NotIn[T any](dbField string, values *[]T) builder.Sqlizer {
	if values == nil || len(*values) == 0 {
		return nil
	}
	return builder.NotIn(dbField, *values)
}
