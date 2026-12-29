# LORM Comprehensive Usage Guide

[中文版](usage_zh.md) | [README](../README.md) | [Examples](../example/README.md)

This guide provides a comprehensive overview of LORM's architecture, APIs, conventions, and best practices.

---

## Table of Contents

- [1. Design Philosophy](#1-design-philosophy)
- [2. Installation & Toolchain](#2-installation--toolchain)
- [3. Model Definition & Struct Tags](#3-model-definition--struct-tags)
- [4. Code Generation (`lormgen`)](#4-code-generation-lormgen)
- [5. Engine Initialization & Configuration](#5-engine-initialization--configuration)
- [6. Core CRUD Operations](#6-core-crud-operations)
  - [Insert](#insert)
  - [Query](#query)
  - [Update](#update)
  - [Delete](#delete)
  - [Raw SQL Reads and Writes](#raw-sql-reads-and-writes)
  - [Write Safety Guard](#write-safety-guard)
- [7. Type-Safe SQL Query Builder](#7-type-safe-sql-query-builder)
- [8. Pagination & Single-Column Queries](#8-pagination--single-column-queries)
- [9. Transaction Management & Concurrency](#9-transaction-management--concurrency)
- [10. Clean Architecture & Repository Pattern](#10-clean-architecture--repository-pattern)
- [11. Custom Projection Models & Joins](#11-custom-projection-models--joins)
- [12. Custom Field Types & JSON Serialization](#12-custom-field-types--json-serialization)
- [13. Statement Lifecycle & Best Practices](#13-statement-lifecycle--best-practices)

---

## 1. Design Philosophy

1. **Generated Field Access**: `lormgen` generates field pointers and value accessors, avoiding reflection when mapping model fields.
2. **Column Accessors**: Reference columns with methods such as `u.LormCols().Name()`. After regeneration, removed or renamed model fields produce compile errors at their call sites.
3. **Explicit SQL**: Queries, joins, and projections are defined by the caller. LORM does not load related records implicitly.
4. **Context-Propagated Transactions**: Pass transactions across service and repository layers through `context.Context`, without separate `*sql.Tx` parameters.
5. **Repository Support**: Embed `lorm.Repository[T]` for common CRUD methods and add custom queries behind application interfaces.

---

## 2. Installation & Toolchain

### Requirements
- **Go 1.27.0** or higher.

### Installing Dependencies and CLI Tool

```bash
# Add LORM library to your project
go get github.com/yvvlee/lorm

# Install the lormgen code generator binary
go install github.com/yvvlee/lorm/cmd/lormgen@latest
```

### Automated Code Generation with `go generate`

Add a `//go:generate` directive inside your model package (e.g., `model/generate.go`):

```go
package model

//go:generate lormgen .
```

Now you can regenerate all model helpers across the project with:

```bash
go generate ./...
```

---

## 3. Model Definition & Struct Tags

LORM supports two model classifications:
- **Table Models**: Represent a physical database table. Must embed `lorm.UnimplementedTable`.
- **Projection Models**: Represent arbitrary query results, custom JOIN outputs, or DTOs. Must embed `lorm.UnimplementedModel`.

### Table Model Example

```go
package model

import (
	"time"
	"github.com/yvvlee/lorm"
)

type User struct {
	lorm.UnimplementedTable `lorm:"users"` // Custom table name override (optional)

	ID        int64     `lorm:"id,primary_key,auto_increment"`
	Name      string    `lorm:"name"`
	Email     string    `lorm:"email"`
	Age       int       `lorm:"age"`
	Version   int64     `lorm:"version"`             // Optimistic lock version counter
	CreatedAt time.Time `lorm:"created_at,created"`  // Auto-filled on insert
	UpdatedAt time.Time `lorm:"updated_at,updated"`  // Auto-refreshed on insert/update
}
```

### Struct Tag Reference Table

| Tag Item | Description | Applicable Types |
| :--- | :--- | :--- |
| `column_name` | Explicitly maps the struct field to the database column name. Defaults to `snake_case` if omitted. | All fields |
| `primary_key` | Marks the field as a primary key. Supports composite primary keys. | Scalars / Integers / Strings |
| `auto_increment` | Marks the field as auto-incrementing. Must also be marked as `primary_key`. Writable models require at least one other database column. | Integers |
| `created` | Auto-populates creation timestamp upon insert when the field is zero-valued. | `time.Time`, `sql.NullTime`, `int64`, `uint64`, `uint32`, `uint`, `int` (64-bit), `string`, and single pointers |
| `updated` | Auto-populates timestamp on insert (when zero) and automatically refreshes to current time on updates. | Same as `created` |
| `version` | Enables optimistic locking. Automatically incremented on `UPDATE`. Max 1 per model. | Built-in integers of at least 32 bits: `int32`, `uint32`, `int64`, `uint64`, `int`, `uint`, their type aliases, and single pointers |
| `json` | Serializes/deserializes the field as JSON (using fast JSON codecs). | Structs, slices, maps |

`created`, `updated`, and `version` are mutually exclusive. A primary key cannot also be an `updated` or `version` field. Auto-increment fields cannot use managed time or version tags. `json` cannot be combined with auto-increment, managed time, or version tags. Conflicting tags and grouped declarations carrying a `lorm` tag fail during generation.

Embedded structs are flattened recursively across files and packages. Nil embedded pointers are initialized as needed when reading field values, inserting, updating, or scanning. Their children use their own values or zero values, rather than becoming SQL `NULL` because an ancestor was nil. Ordinary pointer fields retain their field-specific null behavior, including those inside embedded structs. Nested database prefixes are concatenated from outermost to innermost. Recursive embedding fails during generation.

### Struct Embedding & Flattening Rules

- **Private Fields**: The generator skips all unexported fields, including unexported embedded fields and their children. Their types and tags are not validated.
- **Model Types**: Models declaring type parameters are rejected during generation. Ordinary generic helper types remain supported.
- **Byte Fields**: Model fields cannot use `sql.RawBytes`, its aliases, or pointers to it, including fields tagged `json`. Generation reports an error and recommends `[]byte`.
- **Name Conflicts**: Flattened fields must produce unique column accessor methods and cannot use the accessor names `All` or `WithAlias`. Direct model fields, including embedded fields, cannot share names with methods generated for that model. Generation reports the model, fields, and conflicting name.
- **Embedded Structs**: Embedded structs are automatically flattened into the parent model's field accessors.
- **Prefixing**: Placing a tag on the embedded struct field prepends that tag value as a prefix to all flattened child column names.
- **Dedicated Lines**: Each field with a `lorm` tag must be declared on its own line (avoid `FieldA, FieldB string \`lorm:"..."\``).
- **Managed Time Rules**: For `int`/`uint` timestamps, values are stored as Unix seconds. For `string`, values use `time.DateTime` (`2006-01-02 15:04:05`). `int8`, `uint8`, `int16`, `uint16`, and `int32` are rejected.

---

## 4. Code Generation (`lormgen`)

`lormgen` parses Go source files, extracts struct metadata, and generates `*_lorm_gen.go` files in the same directory.

When selecting individual files, the generator also loads sibling Go source files to resolve embedded types and type aliases. It uses the same source selection rules as directory generation, excluding test files and generated files. Only selected files receive generated output; `--ignore` filters generation targets, not source dependencies.

All input directories are loaded, validated, and formatted in memory before any output file is written. Failures in these stages do not create or overwrite output files. Filesystem errors during writing are returned immediately.

### CLI Usage

```bash
lormgen [flags] <directory|file>...
```

### Command Flags

| Flag | Default | Description |
| :--- | :--- | :--- |
| `--field-mapper` | `snake` | Field name mapper: `snake`, `camel`, or `same` |
| `--table-mapper` | `snake` | Table name mapper: `snake`, `camel`, or `same` |
| `--table-prefix` | `""` | Global prefix for generated table names (e.g. `tbl_`) |
| `--table-suffix` | `""` | Global suffix for generated table names |
| `--tag-key` | `lorm` | Struct tag key |
| `--file-suffix` | `_lorm_gen` | Suffix for generated Go source files; empty values also use the default |
| `--ignore` | `""` | Glob pattern to exclude files (can be specified multiple times) |

Generated files preserve source `//go:build` constraints and convert legacy `// +build` constraints when needed. OS and architecture restrictions in source filenames are also included in the generated build constraint.

### What `lormgen` Generates

For every model, `lormgen` generates:
- `TableName() string`: Resolves the table name.
- `LormCols()`: Returns typed column name accessors (with `.WithAlias()` support).
- `LormFieldPtr(name string) any`: Direct pointer getter for zero-reflection `sql.Rows` scanning.
- `LormFieldValue(name string) any`: Direct value getter for zero-reflection query parameter binding.
- `LormModelDescriptor()`: Cached pointer to primary key metadata and field descriptors.
- Write hooks (`BeforeInsertHook`, `BeforeUpdateHook`) for automatic timestamps and versioning.

---

## 5. Engine Initialization & Configuration

`lorm.Engine` manages the underlying `*sql.DB` connection pool, SQL dialect behavior, transaction sessions, and logging.

### Basic Initialization

```go
package main

import (
	"log"
	"time"

	_ "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/mattn/go-sqlite3"
	"github.com/yvvlee/lorm"
)

func main() {
	// MySQL example
	engine, err := lorm.NewEngine(
		"mysql",
		"user:password@tcp(127.0.0.1:3306)/mydb?parseTime=true&charset=utf8mb4",
		lorm.WithMaxOpenConns(100),
		lorm.WithMaxIdleConns(20),
		lorm.WithConnMaxLifetime(time.Hour),
		lorm.WithConnMaxIdleTime(30*time.Minute),
	)
	if err != nil {
		log.Fatalf("failed to initialize lorm engine: %v", err)
	}
	defer engine.Close()
}
```

### Multi-Database Dialects

LORM detects default dialect rules (placeholder format, identifier quoting, `RETURNING`, `FOR UPDATE`) automatically based on the driver name:

| Driver Name | Placeholder | Quoting Style | Auto ID Retrieval | Lock Support |
| :--- | :--- | :--- | :--- | :--- |
| `mysql` | `?` | Backticks (`` `col` ``) | `LastInsertId` | `FOR UPDATE` |
| `pgx` / `postgres` | `$1, $2` | Double Quotes (`"col"`) | `RETURNING` | `FOR UPDATE` |
| `sqlite` / `sqlite3` | `?` | Double Quotes (`"col"`) | `RETURNING` on SQLite ≥ 3.35.0; `LastInsertId` on older versions | N/A |

SQLite initialization executes `SELECT sqlite_version()` once to detect `RETURNING` support from the runtime library, including when a driver links to system SQLite. Detection uses the context passed to `NewEngineContext`. Query or version-parsing failures return an initialization error and close the database pool. Other drivers skip this detection.

Options are applied after detection, in caller-supplied order. Use `WithSupportsReturning(false)` to force `LastInsertId`, or `WithSupportsReturning(true)` to explicitly enable `RETURNING`. `WithDialectConfig` replaces the complete dialect configuration, including detected values. `DefaultDialectConfig` only returns static defaults, so SQLite's `SupportsReturning` remains `false` there; use `engine.SupportsReturning()` to inspect the effective setting after initialization.

### Customizing Dialect Behavior

You can override dialect options at engine initialization:

```go
dialect := lorm.DefaultDialectConfig("pgx")
dialect.SupportsForUpdate = true

engine, err := lorm.NewEngine(
	"pgx",
	"postgres://user:pass@localhost:5432/mydb?sslmode=disable",
	lorm.WithDialectConfig(dialect),
)
```

---

## 6. Core CRUD Operations

### Insert

#### Single Insert
```go
user := &User{Name: "Alice", Email: "alice@example.com"}
rowsAffected, err := engine.Insert[*User]().
	AddModel(user).
	Exec(ctx)

// If the driver supports RETURNING or LastInsertId, user.ID is backfilled automatically.
```

#### Batch Insert & ID Backfill Semantics
```go
users := []*User{
	{Name: "Bob", Email: "bob@example.com"},
	{Name: "Charlie", Email: "charlie@example.com"},
}

// Standard batch insert, at most 1000 models per statement by default:
_, err := engine.Insert[*User]().
	AddModels(users...).
	Exec(ctx)

// If you need auto-generated IDs backfilled into each model in a batch:
_, err := engine.Insert[*User]().
	AddModels(users...).
	RequireIDBackfill(). // Executes row-by-row inside an automatic transaction
	Exec(ctx)
```

`BatchSize(n)` sets the maximum number of models per INSERT and requires a positive size. The default is `lorm.DefaultInsertBatchSize` (1000). For example, use `engine.Insert[*User]().BatchSize(500).AddModels(users...).Exec(ctx)`. Split batches share a transaction. An existing transaction is reused; propagate errors to its owner to trigger rollback. Failed execution returns zero rows and an error. Reduce the batch size for wide models to stay within the database parameter limit. `Exec` resets the size to the default; `Clone` retains it.

Ordinary multi-model inserts never backfill IDs, even when the final batch contains one model. `RequireIDBackfill()` always executes one model per statement. If a generated ID is needed but the dialect supports neither `RETURNING` nor `LastInsertId`, both single-model and multi-model inserts fail before executing SQL. Explicit IDs do not require backfill support. Rolling back a transaction does not undo IDs already written to models.

> **Note on Primary Keys**:
> - If an `auto_increment` primary key is zero (`0`), LORM omits it from the `INSERT` column list so the database generates it.
> - If it is non-zero, LORM writes the explicit value.
> - Every model in a batch must produce the same columns in the same order and the same auto-increment policy. A mismatch returns an error before any SQL is executed, including with `RequireIDBackfill()`. Insert models with zero and non-zero auto-increment IDs in separate calls.

---

### Query

#### Count results (`Count`)

```go
total, err := engine.Query[*User]().
	Where(builder.Eq{"status": "active"}).
	Count(ctx)
```

`Count(ctx)` returns `(uint64, error)`. It ignores ordering, limit, and offset, while preserving filtering, `DISTINCT`, grouping, and `HAVING`. Grouped queries count groups, not their input rows. This is a terminal method: the statement resets after success or failure. `Page` continues to query the total before fetching the requested page.

#### Check for results (`Exist`)

`Exist(ctx)` returns `(bool, error)` without mapping a model. Simple queries use `SELECT 1 ... LIMIT 1`. Custom projections, distinct queries, and grouped queries retain the original query inside an outer query that returns only a constant and at most one row. `Limit(0)` returns `false`; offsets remain effective. This terminal method resets the statement after success or failure.

#### Preview SQL (`ToSql`)

```go
stmt := engine.Query[*User]().Where(builder.Eq{"id": 42})
query, args, err := stmt.ToSql()
```

`ToSql()` is available on select, update, and delete statements. It returns SQL and bound arguments separately, with the engine's placeholder format applied. It does not execute, reset, or change the statement. Update/delete write guards are still checked by `Exec`. Insert preview is not provided because preparing insert models can run mutating hooks and ID backfill can require multiple statements.

For raw SQL, positional placeholder conversion treats `?` as a parameter without parsing SQL quotes or comments. In formats such as PostgreSQL's `$1`, write `??` for a literal question mark. Question-mark dialects leave SQL unchanged. Engine calls with no arguments skip conversion. Prefer binding string values as arguments instead of putting literal question marks in SQL strings.

Column accessors are also available without a model instance: `cols := User_Cols()`. `LormCols()` returns the same shared default object. The accessor type is unexported; its column methods remain available across packages. `WithAlias("u")` returns an independent accessor.

### Condition shortcuts

`SelectStmt`, `UpdateStmt`, and `DeleteStmt` provide `Eq`, `NotEq`, `Gt`, `Gte`, `Lt`, `Lte`, `In`, `NotIn`, `Like`, `NotLike`, `IsNull`, `IsNotNull`, and `Between`. Calls add AND conditions and use the same escaping and parameter binding as `Where(builder...)`. Comparisons accept ordered values including `time.Time`; `In` and `NotIn` accept typed slices.

```go
cols := User_Cols()
users, err := repo.QueryStmt().
    Eq(cols.Name(), "Alice").
    Gte(cols.Age(), 18).
    In(cols.ID(), []int64{1, 2, 3}).
    Find(ctx)
```

`Eq(field, nil)` remains an equality with a bound NULL value, not `IS NULL`. Slices passed to `Eq` remain one bound value, not an IN predicate. Use `IsNull` and `In` explicitly. Nested OR/AND groups continue to use `Where(builder.Or{...})` or `Where(builder.And{...})`.

#### Querying a Single Row (`Get`)
`Get` returns `(model T, err error)`. A missing row returns `nil, nil` for model pointers:

```go
var u User
user, err := engine.Query[*User]().
	Where(builder.Eq{u.LormCols().ID(): 42}).
	Get(ctx)
if err != nil {
	return err
}
if user == nil {
	log.Println("User not found")
	return nil
}
```

#### Querying Multiple Rows (`Find`)
`Find` returns `([]T, error)`:

```go
var u User
c := u.LormCols()

users, err := engine.Query[*User]().
	Where(builder.Gte(c.Age(), 18)).
	Desc(c.CreatedAt()).
	Limit(20).
	Find(ctx)
```

---

### Update

#### Typed conditions and partial updates

The [runnable example](../example/typed_fields/model_test.go) uses a Member table. Generated setters check value types. SetFields checks the target model. Ordinary table models also support typed updates.

```go
c := Member_Cols()
_, err := engine.Update[*Member]().
    SetFields(
        c.SetActive(false),
        c.SetBioNull(),
    ).
    Where(c.AgeBetween(18, 60), c.IDIn(42, 43)).
    Exec(ctx)
```

Queries, updates and deletes accept `Where(c.AgeGte(18), c.ActiveEq(true))` as an AND group. Pass a predicate slice with `Where(conditions)` or `And(conditions...)`. When the first argument is a SQL string, subsequent arguments remain bound values.

`c.Age()` returns the column name and `c.AgeEq(18)` returns `builder.Eq{c.Age(): 18}`. Conditions support aliases and composition with `builder.And` and `builder.Or`. Assignments always use unqualified names. You can mix SetFields with Set and SetMap. Manual updates require explicit filters and leave timestamps and version management to the caller.

- Scalars support Eq, NotEq, In and NotIn. Numbers, strings and time.Time also support Gt, Gte, Lt, Lte and Between.
- Strings support Like and NotLike with caller-supplied wildcards. All columns support IsNull and IsNotNull.
- Use `c.AgeIn(ages...)` for slices. Empty In is false. Empty NotIn is true. Avoid relying on a potentially empty NotIn as the only filter for updates or deletes.

#### Omitting columns with Field[T]

The zero value of `Age lorm.Field[int]` and `lorm.Unset[int]()` omit age on insert and preserve it on SetModel. Use `lorm.Null[int]()` for SQL NULL and `lorm.Value(0)` for zero. Instances support Set, SetNull and Reset. Binding an unset field to a fixed placeholder returns ErrFieldUnset. Batch rows require matching nonempty column lists.

Unselected fields on fresh models stay unset when declared as Field. Ordinary fields still write their zero values. Use `json:",omitzero"` to omit unset keys while preserving explicit null. For JSON columns use the generated null setter to write SQL NULL.

Keep primary keys, auto-increment columns, managed timestamps and versions outside Field. Avoid pointers to Field, nested Field and additional nullable wrappers.

**Migration** Upgrade LORM and lormgen together, then regenerate the models. Use `lorm.ColumnValue[lorm.Table]` in handwritten update hooks. If a field conflicts with a generated method, rename the Go field and preserve the column name with a tag.

#### Partial Updates (`Set` / `SetMap`)
For dynamic columns, use `SetMap` or `Set` to avoid overwriting unassigned fields with zero-values:

```go
var u User
c := u.LormCols()

rowsAffected, err := engine.Update[*User]().
	ID(42).
	SetMap(map[string]any{
		c.Name(): "Alice Updated",
		c.Age():  30,
	}).
	Exec(ctx)
```

#### Atomic Increments & Custom Expressions
```go
_, err := engine.Update[*User]().
	ID(42).
	Set(c.Age(), builder.Expr("age + 1")).
	Exec(ctx)
```

#### Full-Model Updates (`SetModel`)
`SetModel` updates ordinary mapped columns and explicitly set Field values:

```go
user.Name = "Alice Full"
_, err := engine.Update[*User]().
	ID(user.ID).
	SetModel(user).
	Exec(ctx)
```

> ⚠️ **Warning**: `SetModel` writes zero values (e.g. `""`, `0`, `false`) to the database. It cannot be combined with `Set`, `SetMap` or `SetFields`.

---

### Delete

#### Delete by Primary Key or Condition
```go
// Delete by ID
rowsAffected, err := engine.Delete[*User]().
	ID(42).
	Exec(ctx)

// Delete by Condition
var u User
rowsAffected, err := engine.Delete[*User]().
	Where(builder.Eq{u.LormCols().Email(): "spam@example.com"}).
	Exec(ctx)
```

---

### Raw SQL Reads and Writes

Use `Engine.SQL` to read rows and `Engine.Exec` to execute writes when a query cannot be expressed with a model statement builder. Both methods reuse the transaction in `ctx` when one is active.

#### Reading Data (`Engine.SQL`)

`Engine.SQL` returns a standard-library `*sql.Rows`. Always close the result set and check the iteration error:

```go
rows, err := engine.SQL(ctx, `
	SELECT id, name, email
	FROM users
	WHERE status = ?
	ORDER BY id
`, "active")
if err != nil {
	return err
}
defer rows.Close()

var users []User
for rows.Next() {
	var user User
	if err := rows.Scan(&user.ID, &user.Name, &user.Email); err != nil {
		return err
	}
	users = append(users, user)
}
if err := rows.Err(); err != nil {
	return err
}
```

#### LORM Scan Helpers

For models with field mappings generated by `lormgen`, use `ScanModel` and `ScanModels` to scan by column name. Use `ScanCol` and `ScanCols` for scalar results; both methods require the SQL result to contain exactly one column.

`GetCol`, `FindCols`, `PageCols`, and `ScanCols` reject `sql.RawBytes`, `*sql.RawBytes`, and aliases of these types using type assertions. Use `[]byte` to retain byte data; it is a distinct type and is accepted. `ScanCol` reads one row and leaves the result set open. Its `sql.RawBytes` values remain valid only until the next `Next`, `Scan`, or `Close` call.

```go
// ScanModel: read the first row into a model.
rows, err := engine.SQL(ctx,
	"SELECT id, name, email FROM users WHERE id = ?", 42,
)
if err != nil {
	return err
}
defer rows.Close()

var user User
if err := lorm.ScanModel(rows, &user); err != nil {
	return err
}
```

```go
// ScanModels: read all rows into a model slice.
rows, err := engine.SQL(ctx,
	"SELECT id, name, email FROM users WHERE status = ?", "active",
)
if err != nil {
	return err
}
defer rows.Close()

var users []*User
if err := lorm.ScanModels(rows, &users); err != nil {
	return err
}
```

```go
// ScanCol: read the single value from the first row.
rows, err := engine.SQL(ctx,
	"SELECT COUNT(1) FROM users WHERE status = ?", "active",
)
if err != nil {
	return err
}
defer rows.Close()

var count int64
if err := lorm.ScanCol(rows, &count); err != nil {
	return err
}
```

```go
// ScanCols: read the single value from every row.
rows, err := engine.SQL(ctx,
	"SELECT id FROM users WHERE status = ? ORDER BY id", "active",
)
if err != nil {
	return err
}
defer rows.Close()

var ids []int64
if err := lorm.ScanCols(rows, &ids); err != nil {
	return err
}
```

#### Writing Data (`Engine.Exec`)

`Engine.Exec` returns a standard-library `sql.Result`, from which you can retrieve the affected row count:

```go
result, err := engine.Exec(ctx,
	"UPDATE users SET status = ? WHERE id = ?",
	"inactive", 42,
)
if err != nil {
	return err
}

rowsAffected, err := result.RowsAffected()
if err != nil {
	return err
}
```

> **Note**: Raw SQL is passed to the database driver unchanged. Bind parameters instead of concatenating user input, and use placeholders for the selected driver: MySQL and SQLite use `?`, while PostgreSQL uses `$1`, `$2`. Raw writes are outside the full-table write protection provided by `Update.Exec` and `Delete.Exec`.

---

### Write Safety Guard

To protect against catastrophic accidental table wipes, `Update.Exec` and `Delete.Exec` inspect the query and reject executions that lack a restrictive `WHERE` clause:

```go
// ❌ Fails with error: "update statement missing WHERE condition"
_, err := engine.Update[*User]().Set("status", "inactive").Exec(ctx)

// ✅ Explicitly bypass the guard when a full-table operation is intentional:
_, err := engine.Update[*User]().
	Set("status", "inactive").
	AllowGlobalWrite().
	Exec(ctx)
```

## 7. Type-Safe SQL Query Builder

LORM includes a SQL builder package (`github.com/yvvlee/lorm/builder`). Use generated `LormCols()` methods to reference model columns:

```go
var u User
c := u.LormCols()
```

### Common Predicates

| Predicate | Go Expression | Rendered SQL Snippet |
| :--- | :--- | :--- |
| **Equality** | `builder.Eq{c.Email(): "a@b.com"}` | `` `email` = ? `` |
| **Not Equal** | `builder.NotEq{c.Age(): 0}` | `` `age` <> ? `` |
| **Comparisons** | `builder.Gt(c.Age(), 18)`, `builder.Lte(c.Age(), 60)` | `` `age` > ? ``, `` `age` <= ? `` |
| **IN / NOT IN** | `builder.In(c.ID(), []int64{1, 2, 3})` | `` `id` IN (?, ?, ?) `` |
| **NULL Checks** | `builder.IsNull(c.DeletedAt())`, `builder.IsNotNull(c.Email())` | `` `deleted_at` IS NULL `` |
| **LIKE** | `builder.Like(c.Name(), "John%")` | `` `name` LIKE ? `` |
| **PostgreSQL Array** | `builder.Any("roles", []string{"admin", "editor"})` | `"roles" = ANY(?)` |

`try.TimeRange` binds `time.Time` values directly, preserving nanoseconds and time zones. CASE conditions and values must produce non-empty expressions; for example, `Case().When(builder.Or{}, "1")` returns an error. `UPDATE SET` values and expressions inside `INSERT VALUES` must also produce non-empty SQL. Empty `Or` groups, `Expr("")`, and `Expr("  ")` return an error. Plain strings and `nil` values are still bound as parameters.

> ⚠️ **Important on `builder.Eq`**: `builder.Eq{field: value}` always renders `field = ?` with `value` as a single parameter. It does NOT convert `nil` to `IS NULL` or expand slices into `IN (...)`. Use `builder.IsNull()` and `builder.In()` explicitly.

Statement `Where`, `Having`, and `SetMap` reject map keys that become the same identifier after quoting, before executing SQL. The check also applies to `Eq` and `NotEq` inside nested `And` and `Or` groups.

### Logical Combinations (`And` / `Or`)

```go
whereClause := builder.And{
	builder.Eq{c.Status(): "active"},
	builder.Or{
		builder.Gt(c.Score(), 90),
		builder.Eq{c.Role(): "admin"},
	},
}

users, err := engine.Query[*User]().
	Where(whereClause).
	Find(ctx)
```

An empty `Or{}` means no condition and is skipped inside `And`, `Or`, `Where`, and `Having`. An `Or` containing only `nil` or empty `Or` predicates is also skipped. Empty `And{}`, `Eq{}`, and `NotEq{}` still mean true.

Absence is distinct from true and false. `In(field, emptySlice)` is false, while `NotIn(field, emptySlice)` is true. Groups simplify according to boolean rules: `Or{NotIn("id", []int{}), Eq{"status": 1}}` is true, not `status = ?`. A final true `WHERE` is omitted; false remains `1=0`. `HAVING` affects grouping semantics, so only absent conditions are omitted; true and false predicates are retained. Updates and deletes without a restrictive condition still require `AllowGlobalWrite()`.

Raw SQL only recognizes standalone `TRUE`, `FALSE`, `1=1`, and `1=0` constants; arbitrary SQL is not analyzed for tautologies. Condition build errors are always returned, even if another branch makes the group true or false.

### Table Aliases with `WithAlias`

When writing complex queries involving joins, use `WithAlias()`:

```go
var u User
c := u.LormCols().WithAlias("u")

ids, err := engine.Query[*User]().
	Select(c.ID()).
	From("users AS u").
	Where(builder.Like(c.Email(), "%@example.com")).
	Desc(c.ID()).
	FindCols[int64](ctx)
```

---

## 8. Pagination & Single-Column Queries

### Pagination with Model Results (`Page`)

`Page(ctx, page, size)` computes the total row count and retrieves the requested page (1-indexed) in one call:

```go
var u User
users, total, err := engine.Query[*User]().
	Where(builder.Eq{u.LormCols().Status(): "active"}).
	Desc(u.LormCols().ID()).
	Page(ctx, 1, 20) // Page 1, 20 items per page

if err != nil {
	return err
}
log.Printf("Found %d users (Total: %d)", len(users), total)
```

### Single-Column Queries (`GetCol`, `FindCols`, `PageCols`)

Use `[]byte` for byte data returned by these methods because the result set is closed before they return.

Use `Asc(columns ...string)` and `Desc(columns ...string)` to sort by column names without concatenating SQL. Both methods quote identifiers, including qualified names such as `u.id`. Calls append ordering terms in sequence, so `Desc(c.CreatedAt()).Asc(c.ID())` sorts by creation time descending, then ID ascending. Multiple columns are supported; zero arguments add nothing. These methods are available on select, update, and delete statements, subject to database support for ordered writes. Use `OrderBy("COALESCE(score, 0) DESC")` for SQL expressions.

Quoted identifiers must be complete. `"a.b"` remains a single identifier. Malformed inputs such as `Asc("\"name\" DESC")` panic immediately.

When selecting a single column or aggregate value, use generic column scanners:

```go
var u User
c := u.LormCols()

// 1. Fetch single scalar value
count, ok, err := engine.Query[*User]().
	Select("COUNT(1)").
	GetCol[int64](ctx)

// 2. Fetch list of single column values
ids, err := engine.Query[*User]().
	Select(c.ID()).
	Where(builder.Gt(c.Age(), 21)).
	FindCols[int64](ctx)

// 3. Paginate single column values
pageIDs, total, err := engine.Query[*User]().
	Select(c.ID()).
	Asc(c.ID()).
	PageCols[int64](ctx, 1, 50)
```

> **Note**: Single-column terminal methods require the SQL result to contain exactly one column. If multiple columns are returned, an error is returned.

---

## 9. Transaction Management & Concurrency

### Context-Propagated Transactions (`Engine.TX`)

LORM provides declarative transaction management. All repository or engine operations that receive the transactional `ctx` automatically participate in the transaction:

```go
err := engine.TX(ctx, func(txCtx context.Context) error {
	_, err := engine.Insert[*User]().
		AddModel(&User{Name: "User 1", Email: "u1@example.com"}).
		Exec(txCtx)
	if err != nil {
		return err // Automatically rolls back
	}

	_, err = engine.Insert[*User]().
		AddModel(&User{Name: "User 2", Email: "u2@example.com"}).
		Exec(txCtx)
	return err // Returning nil commits the transaction
})
```

The outermost `TX` or `TXWithOptions` call that starts a transaction cleans it up on exit, including callback errors, panics, and `runtime.Goexit()`. Panics continue to propagate, and `Goexit()` still terminates the current goroutine. Cleanup does not wait for `engine.Close()`. A completed transaction does not issue another rollback operation to the database.

### Nested Transactions

Calling `Engine.TX` with a `context` that already carries an active transaction session reuses the existing transaction rather than opening a redundant one.

### Custom Transaction Options (`TXWithOptions`)

```go
opts := &sql.TxOptions{
	Isolation: sql.LevelSerializable,
	ReadOnly:  false,
}

err := engine.TXWithOptions(ctx, opts, func(txCtx context.Context) error {
	// Transaction runs with SERIALIZABLE isolation
	return nil
})
```

### Pessimistic Row Locking (`FOR UPDATE`)

Call `Lock` or `LockByField` on repositories inside an active transaction:

```go
err := engine.TX(ctx, func(txCtx context.Context) error {
	user, err := userRepo.Lock(txCtx, userID)
	if err != nil {
		return err
	}

	user.Balance -= 100
	_, err = userRepo.Update(txCtx, user)
	return err
})
```

> **Note**: Row locking requires an active transaction (`Engine.TX`). Outside a transaction, the database immediately releases the row lock, so LORM returns an error.

### Optimistic Locking (`version`)

Add a `version` tag to a built-in integer field of at least 32 bits. Generation rejects 8-bit and 16-bit integers:

```go
type Product struct {
	lorm.UnimplementedTable
	ID      int64 `lorm:"id,primary_key,auto_increment"`
	Stock   int   `lorm:"stock"`
	Version int64 `lorm:"version"`
}
```

When updating via `Update.SetModel(product)`:
1. LORM renders: `UPDATE products SET stock = ?, version = version + 1 WHERE id = ? AND version = ?`.
2. If another concurrent process modified the record first, `rowsAffected` will be `0`, indicating a conflict.

---

## 10. Clean Architecture & Repository Pattern

LORM's `lorm.Repository[T]` encapsulates common single-table operations (`Get`, `GetByField`, `Lock`, `Exist`, `Insert`, `InsertAll`, `Update`, `UpdateMap`, `Delete`, `DeleteByField`).

Use `QueryStmt()`, `InsertStmt()`, `UpdateStmt()`, or `DeleteStmt()` to build a custom statement for the repository's model. Each call returns an independent statement without executing SQL.

### Recommended Repository Implementation

```go
package repository

import (
  "context"
  "github.com/yvvlee/lorm"
  "github.com/yvvlee/lorm/builder"
  "yourproject/model"
)

// 1. Define clean interface for the domain layer
type UserRepository interface {
  Get(ctx context.Context, id any) (*model.User, error)
  Insert(ctx context.Context, user *model.User) (int64, error)
  Update(ctx context.Context, user *model.User) (int64, error)
  FindAdults(ctx context.Context, page, size uint64) ([]*model.User, uint64, error)
}

// 2. Concrete implementation embedding generic repository
type UserRepositoryImpl struct {
  *lorm.Repository[*model.User]
}

var _ UserRepository = (*UserRepositoryImpl)(nil)

func NewUserRepository(engine *lorm.Engine) *UserRepositoryImpl {
  return &UserRepositoryImpl{
    Repository: engine.Repository[*model.User](),
  }
}

// 3. Implement custom query methods
func (r *UserRepositoryImpl) FindAdults(ctx context.Context, page, size uint64) ([]*model.User, uint64, error) {
  var u model.User
  return r.QueryStmt().
    Where(builder.Gte(u.LormCols().Age(), 18)).
    Desc(u.LormCols().ID()).
    Page(ctx, page, size)
}
```

---

## 11. Custom Projection Models & Joins

When query results aggregate columns across multiple tables or do not map directly to a single table entity, embed `lorm.UnimplementedModel`:

```go
package model

import "github.com/yvvlee/lorm"

type UserOrderSummary struct {
	lorm.UnimplementedModel

	UserID       int64  `lorm:"user_id"`
	UserName     string `lorm:"user_name"`
	TotalOrders  int64  `lorm:"total_orders"`
	TotalSpent   int64  `lorm:"total_spent"`
}
```

Run `lormgen` to generate field scanners, then query with explicit SQL joins:

```go
summaries, err := engine.Query[*model.UserOrderSummary]().
	Select(
		"u.id AS user_id",
		"u.name AS user_name",
		"COUNT(o.id) AS total_orders",
		"COALESCE(SUM(o.amount), 0) AS total_spent",
	).
	From("users AS u").
	LeftJoin("orders AS o ON u.id = o.user_id").
	GroupBy("u.id", "u.name").
	Find(ctx)
```

---

## 12. Custom Field Types & JSON Serialization

### Built-in JSON Fields

Annotate struct or slice fields with `,json` in the struct tag:

```go
type Address struct {
	City    string `json:"city"`
	Street  string `json:"street"`
	ZipCode string `json:"zip_code"`
}

type Customer struct {
	lorm.UnimplementedTable
	ID      int64    `lorm:"id,primary_key,auto_increment"`
	Address Address  `lorm:"address,json"` // Stored as JSON string/binary in DB
	Tags    []string `lorm:"tags,json"`    // Stored as JSON array in DB
}
```

Fields tagged `json` use `JSONMarshal` and `JSONUnmarshal`, including pointer fields. Database conversion interfaces (`sql.Scanner` and `driver.Valuer`) on these fields are not called. To use those interfaces, omit the `json` tag. With the default JSON codec, implement `json.Marshaler` and `json.Unmarshaler` to customize JSON encoding and decoding.

JSON fields use the standard library `encoding/json` by default. Applications that
need higher JSON throughput can replace the compatible hooks once during startup:

```go
import (
	"github.com/bytedance/sonic"
	"github.com/yvvlee/lorm"
)

func init() {
	lorm.JSONMarshal = sonic.Marshal
	lorm.JSONUnmarshal = sonic.Unmarshal
}
```

Configure these hooks before concurrent access begins; changing them at runtime can
cause a data race.

### Custom Type Converters via `ScannerValuer`

For custom data formats, implement standard Go `driver.Valuer` and `sql.Scanner` interfaces on your type:

```go
package customtype

import (
	"database/sql/driver"
	"strings"
	"github.com/yvvlee/lorm"
)

type StringSlice []string

// Compile-time assertion
var _ lorm.ScannerValuer = (*StringSlice)(nil)

func (s StringSlice) Value() (driver.Value, error) {
	return strings.Join(s, ","), nil
}

func (s *StringSlice) Scan(src any) error {
	if src == nil {
		*s = nil
		return nil
	}
	switch v := src.(type) {
	case string:
		*s = strings.Split(v, ",")
	case []byte:
		*s = strings.Split(string(v), ",")
	}
	return nil
}
```

---

## 13. Statement Lifecycle & Best Practices

1. **Lightweight Statement Creation**: Statement builders (`Query`, `Insert`, `Update`, `Delete`) are lightweight structs. Always instantiate a fresh chain per database call.
2. **Goroutine Safety**: Statement builders are mutable and **NOT** thread-safe across concurrent goroutines. Do not share a statement instance across goroutines.
3. **Cloning Statements**: To branch queries from a shared base condition, call `.Clone()`:
   ```go
   baseQuery := engine.Query[*User]().Where(builder.Eq{u.LormCols().Status(): "active"})
   adminQuery := baseQuery.Clone().Where(builder.Eq{u.LormCols().Role(): "admin"})
   ```
4. **Use Typed Column Accessors**: Prefer `u.LormCols().FieldName()` over handwritten column names so model field changes can be checked at compile time after regeneration.

## Using an existing connection pool

Use `lorm.NewEngineWithDB(ctx, db, driverName, options...)` to wrap an existing `*sql.DB`. A nil pool returns an error. This constructor does not ping; SQLite initialization queries its version to detect dialect capabilities. Failure leaves the supplied pool open. On success, `Engine.Close()` closes the shared pool. `Engine.DB()` returns the same pool for access to Stats and other pool operations.


### Configuration and SQL boundaries

Explicit zero values in `WithMaxOpenConns`, `WithConnMaxLifetime`, and `WithConnMaxIdleTime` clear existing pool limits. Omitted options preserve the pool settings. Nil options return an indexed error. `WithIgnoreStrategy` overrides the dialect default; repeated `Ignore()` calls are idempotent.

Construct repositories through the Engine factory and access their engine through `Engine()`. Repository zero values are not usable. `Eq` and `NotEq` parenthesize SELECT subqueries. Required empty SQL fragments return rendering errors; `Where(nil)` remains optional. INSERT rows must have consistent widths matching any explicit column list. Without a column list, empty `Values()` retains MySQL's empty-row syntax.

### Generator file handling

Recursive discovery skips vendor, testdata, dot-prefixed and underscore-prefixed directories; explicit paths remain supported. Other generators' Go files can supply models. Lorm outputs are excluded by their header or the configured suffix.

Output files stay next to their sources. Metadata records only the source filename, independent of the invocation directory. Suffixes cannot contain path separators. All targets are checked before writing; handwritten files are rejected. Identical output preserves modification times, and changed files are replaced using a temporary file in the same directory. Removed model declarations produce a stale-output warning, without automatic deletion.
