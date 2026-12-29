# LORM 完整使用指南

[English](usage.md) | [README](../README_ZH.md) | [可运行示例](../example/README.md)

本文档系统介绍 LORM 的架构设计、API 规范、用法约定与生产最佳实践。

---

## 目录

- [1. 设计哲学](#1-设计哲学)
- [2. 安装与工具链](#2-安装与工具链)
- [3. 模型定义与 Struct Tag 规范](#3-模型定义与-struct-tag-规范)
- [4. 代码生成工具 (`lormgen`)](#4-代码生成工具-lormgen)
- [5. Engine 初始化与配置](#5-engine-初始化与配置)
- [6. 核心 CRUD 操作](#6-核心-crud-操作)
  - [插入数据 (Insert)](#插入数据-insert)
  - [查询数据 (Query)](#查询数据-query)
  - [更新数据 (Update)](#更新数据-update)
  - [删除数据 (Delete)](#删除数据-delete)
  - [原生 SQL 读写](#原生-sql-读写)
  - [全表写入限制](#全表写入限制)
- [7. 强类型 SQL 构建器](#7-强类型-sql-构建器)
- [8. 分页与单列查询](#8-分页与单列查询)
- [9. 事务管理与并发控制](#9-事务管理与并发控制)
- [10. 整洁架构与 Repository 最佳实践](#10-整洁架构与-repository-最佳实践)
- [11. 自定义投影模型与复杂 JOIN](#11-自定义投影模型与复杂-join)
- [12. 自定义字段类型与 JSON 序列化](#12-自定义字段类型与-json-序列化)
- [13. Statement 生命周期与最佳实践](#13-statement-生命周期与最佳实践)

---

## 1. 设计哲学

1. **生成字段访问代码**：`lormgen` 生成字段指针和值访问器，模型字段映射无需运行时反射。
2. **列名访问器**：通过 `u.LormCols().Name()` 引用列名。模型字段删除或重命名后，重新生成代码可让相关调用在编译时报错。
3. **显式 SQL**：查询、关联和返回字段由调用方指定，不隐式加载关联数据。
4. **Context 事务传递**：通过 `context.Context` 在业务层和仓储层之间传递事务，无需单独传入 `*sql.Tx`。
5. **Repository 支持**：内嵌 `lorm.Repository[T]` 复用常用增删改查方法，并通过业务接口封装自定义查询。

---

## 2. 安装与工具链

### 环境要求
- **Go 1.27.0** 或更高版本。

### 安装依赖库与代码生成器

```bash
# 安装 LORM 核心库
go get github.com/yvvlee/lorm

# 安装 lormgen 命令行工具
go install github.com/yvvlee/lorm/cmd/lormgen@latest
```

### 配合 `go generate` 自动化生成

在包含数据模型的包中（如 `model/generate.go`）添加指令：

```go
package model

//go:generate lormgen .
```

后续只需在项目根目录运行以下命令即可重新生成全工程的模型辅助代码：

```bash
go generate ./...
```

---

## 3. 模型定义与 Struct Tag 规范

LORM 将模型分为两类：
- **数据表模型 (Table Model)**：映射数据库物理表，必须嵌入 `lorm.UnimplementedTable`。
- **投影模型 (Projection Model)**：映射多表关联查询结果或自定义 DTO，必须嵌入 `lorm.UnimplementedModel`。

### 表模型示例

```go
package model

import (
	"time"
	"github.com/yvvlee/lorm"
)

type User struct {
	lorm.UnimplementedTable `lorm:"users"` // 自定义表名（可选）

	ID        int64     `lorm:"id,primary_key,auto_increment"`
	Name      string    `lorm:"name"`
	Email     string    `lorm:"email"`
	Age       int       `lorm:"age"`
	Version   int64     `lorm:"version"`             // 乐观锁版本号
	CreatedAt time.Time `lorm:"created_at,created"`  // 插入时零值自动填充时间
	UpdatedAt time.Time `lorm:"updated_at,updated"`  // 插入与更新时自动刷新时间
}
```

### Struct Tag 规范说明

| Tag 项 | 功能说明 | 适用类型 |
| :--- | :--- | :--- |
| `列名 (column_name)` | 显式指定该字段对应的数据库列名。缺省时默认转为 `snake_case`。 | 所有字段 |
| `primary_key` | 声明为主键字段。支持复合主键。 | 标量类型 / 整数 / 字符串 |
| `auto_increment` | 声明为自增字段。必须同时具备 `primary_key`。可写模型必须另有至少一个数据库字段。 | 整数类型 |
| `created` | 插入数据且字段为零值时，自动填充当前时间。 | `time.Time`, `sql.NullTime`, `int64`, `uint64`, `uint32`, `uint`, 64位 `int`, `string` 及其一层指针 |
| `updated` | 插入时零值填充时间，并在更新模型时自动刷新为当前时间。 | 同 `created` |
| `version` | 声明为乐观锁版本字段，更新时自动作为条件比对并自增。每个模型最多 1 个。 | 至少 32 位的内置整数：`int32`、`uint32`、`int64`、`uint64`、`int`、`uint`，及其类型别名或一层指针 |
| `json` | 自动进行 JSON 序列化与反序列化。 | 结构体、切片、Map |

`created`、`updated`、`version` 互斥。`primary_key` 不能同时标记 `updated` 或 `version`。`auto_increment` 不能同时标记时间维护或版本字段。`json` 不能与自增、时间维护或版本标记组合。冲突标记和带 `lorm` tag 的合并字段声明会在生成阶段报错。

### 结构体嵌套与展开规则

- **私有字段**：生成器跳过所有未导出字段，包括私有嵌入字段及其子字段。被跳过字段的类型和 tag 不参与校验。
- **模型类型**：不支持带类型参数的泛型模型，生成阶段直接报错。普通泛型辅助类型不受影响。
- **字节字段**：模型字段不能使用 `sql.RawBytes`、其别名或指针，标记 `json` 也不例外。生成阶段报错，并提示改用 `[]byte`。
- **名称冲突**：展开后的字段不能生成同名列访问方法，也不能占用列访问器的 `All`、`WithAlias`。模型的直接字段及嵌入字段不能与实际生成的模型方法同名。冲突在生成阶段报错，错误包含模型、字段及冲突名称。
- **内嵌结构体展开**：内嵌结构体会递归展开到父模型的列访问器中，支持跨文件、跨包及多层指针嵌入。读取字段值、插入、更新和扫描时，会按需逐层初始化空的嵌入指针，并使用子字段自身的值或零值。嵌入指针为空不表示其子字段为 SQL `NULL`；普通指针字段为空仍按该字段的空值规则处理，包括嵌入结构体内部的普通指针字段。循环嵌入在生成阶段报错。
- **列名前缀**：在内嵌结构体字段上声明 tag 可以为其展开的所有子列名添加统一前缀。多层嵌入的前缀按从外到内的顺序连接。
- **独立行声明**：凡带有 `lorm` tag 的字段必须单独占用一行，避免 `FieldA, FieldB string \`lorm:"..."\`` 这种合并声明。
- **时间类型约束**：时间字段为整数时保存 Unix 时间戳（秒）；为字符串时使用 `time.DateTime` (`2006-01-02 15:04:05`)。`int8`、`uint8`、`int16`、`uint16`、`int32` 不支持作为时间托管字段。

---

## 4. 代码生成工具 (`lormgen`)

`lormgen` 扫描 Go 源码文件，解析结构体元数据，并在同一目录下生成 `*_lorm_gen.go` 源码。

指定单个文件时，生成器也会加载同目录的 Go 源码，以解析嵌入类型和类型别名。源码选择规则与目录生成一致，排除测试文件和生成文件。只有指定文件会生成输出；`--ignore` 筛选生成目标，不排除类型解析所需的源码。

所有输入目录的加载、校验和代码格式化完成后，才会将内存中的生成内容写入文件。任一输入在这些阶段失败，都不会创建或覆盖输出文件。写入阶段的文件系统错误会直接返回。

### 命令行用法

```bash
lormgen [flags] <directory|file>...
```

### 常用参数说明

| 参数 | 默认值 | 作用说明 |
| :--- | :--- | :--- |
| `--field-mapper` | `snake` | 字段名映射规则：`snake`、`camel` 或 `same` |
| `--table-mapper` | `snake` | 表名映射规则：`snake`、`camel` 或 `same` |
| `--table-prefix` | `""` | 生成表名的统一定义前缀（如 `t_`） |
| `--table-suffix` | `""` | 生成表名的统一定义后缀 |
| `--tag-key` | `lorm` | 结构体 Tag Key |
| `--file-suffix` | `_lorm_gen` | 生成 Go 文件的命名后缀；空值也使用默认后缀 |
| `--ignore` | `""` | 忽略文件的 Glob 模式（可多次指定） |

生成文件保留源文件的 `//go:build` 条件。仅有旧式 `// +build` 时会转换为新格式。文件名中的系统和架构限制也会写入生成文件的编译条件。

### 生成的代码包含什么

`lormgen` 为每个模型生成：
- `TableName() string`：解析模型对应的数据表名。
- `LormCols()`：强类型列名访问器（支持 `.WithAlias()` 别名）。
- `LormFieldPtr(name string) any`：直接指针访问器，实现零反射快速 `sql.Rows` 结果扫描。
- `LormFieldValue(name string) any`：直接值访问器，实现零反射 SQL 参数提取。
- `LormModelDescriptor()`：主键元数据与字段描述符缓存指针。
- 写入 Hook（`BeforeInsertHook`、`BeforeUpdateHook`），处理时间戳与乐观锁自增。

---

## 5. Engine 初始化与配置

`lorm.Engine` 管理底层 `*sql.DB` 连接池、数据库方言规则、事务会话和日志系统。

### 初始化示例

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
	// 以 MySQL 为例
	engine, err := lorm.NewEngine(
		"mysql",
		"user:password@tcp(127.0.0.1:3306)/mydb?parseTime=true&charset=utf8mb4",
		lorm.WithMaxOpenConns(100),
		lorm.WithMaxIdleConns(20),
		lorm.WithConnMaxLifetime(time.Hour),
		lorm.WithConnMaxIdleTime(30*time.Minute),
	)
	if err != nil {
		log.Fatalf("初始化 Engine 失败: %v", err)
	}
	defer engine.Close()
}
```

### 多数据库方言支持

LORM 根据传入的 driver name 自动匹配标准方言行为：

| Driver Name | 占位符格式 | 标识符转义 | 自增 ID 获取机制 | 行锁语法支持 |
| :--- | :--- | :--- | :--- | :--- |
| `mysql` | `?` | 反引号 (`` `col` ``) | `LastInsertId` | `FOR UPDATE` |
| `pgx` / `postgres` | `$1, $2` | 双引号 (`"col"`) | `RETURNING` | `FOR UPDATE` |
| `sqlite` / `sqlite3` | `?` | 双引号 (`"col"`) | SQLite ≥ 3.35.0 使用 `RETURNING`，旧版本使用 `LastInsertId` | 不支持 |

SQLite 初始化时会执行一次 `SELECT sqlite_version()`，按实际运行的 SQLite 版本判断 `RETURNING` 支持情况。这也适用于链接系统 SQLite 的驱动。检测使用 `NewEngineContext` 传入的 context；版本查询或解析失败会返回初始化错误并关闭连接池。其他驱动不执行此检测。

配置项在检测之后按传入顺序应用。可用 `WithSupportsReturning(false)` 强制使用 `LastInsertId`，或用 `WithSupportsReturning(true)` 显式启用 `RETURNING`。`WithDialectConfig` 会覆盖完整方言配置，包括检测结果。`DefaultDialectConfig` 只返回静态默认值，SQLite 的 `SupportsReturning` 仍为 `false`；初始化后的有效值通过 `engine.SupportsReturning()` 查询。

### 自定义方言配置

若使用特殊的数据库驱动或需精细微调，可通过配置项覆盖：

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

## 6. 核心 CRUD 操作

### 插入数据 (Insert)

#### 单条插入
```go
user := &User{Name: "Alice", Email: "alice@example.com"}
rowsAffected, err := engine.Insert[*User]().
	AddModel(user).
	Exec(ctx)

// 驱动支持 RETURNING 或 LastInsertId 时，自增 ID 会自动回填至 user.ID
```

#### 批量插入与 ID 回填语义
```go
users := []*User{
	{Name: "Bob", Email: "bob@example.com"},
	{Name: "Charlie", Email: "charlie@example.com"},
}

// 1. 标准批量插入，默认每批最多 1000 个模型：
_, err := engine.Insert[*User]().
	AddModels(users...).
	Exec(ctx)

// 自定义每批模型数，必须大于 0：
_, err = engine.Insert[*User]().BatchSize(500).AddModels(users...).Exec(ctx)

// 2. 需要对每个模型回填自增 ID 时：
_, err := engine.Insert[*User]().
	AddModels(users...).
	RequireIDBackfill(). // 在事务中退化为逐行执行并回填 ID
	Exec(ctx)
```

默认分批大小为 `lorm.DefaultInsertBatchSize`（1000）。分批使用同一事务；已有事务时复用调用方事务，错误须由调用方继续返回以触发回滚。执行失败时返回错误和 0 行。`BatchSize` 按模型数限制，字段较多时须根据数据库参数上限调小。`Exec` 后恢复默认大小；`Clone` 保留当前设置。

普通批量插入不回填 ID，包括最后一批只有一个模型的情况。`RequireIDBackfill()` 始终逐行执行。当模型需要生成 ID，但方言配置不支持 `RETURNING` 和 `LastInsertId` 时，单条和批量插入都会在执行 SQL 前报错。显式指定 ID 时不需要回填能力。事务回滚不会撤销模型上已回填的 ID。

> **主键状态处理机制**：
> - 自增主键为零值（`0`）时，LORM 会在 `INSERT` 语句中省略该列，由数据库自动生成。
> - 自增主键为非零值时，LORM 会显式插入该指定值。
> - 同一批次所有模型的写入字段、字段顺序和自增主键处理方式必须完全一致，否则在执行任何 SQL 前返回错误。`RequireIDBackfill()` 同样遵守这一要求。自增主键为零值和非零值的模型需要分开调用插入。

---

### 查询数据 (Query)

#### 统计数量 (`Count`)

```go
total, err := engine.Query[*User]().
	Where(builder.Eq{"status": "active"}).
	Count(ctx)
```

`Count(ctx)` 返回 `(uint64, error)`。它忽略排序、Limit 和 Offset，保留筛选、`DISTINCT`、分组和 `HAVING`。分组查询返回分组数量。它属于终结方法，无论成功或失败都会重置 Stmt。`Page` 仍会先查询总数，再查询当前页。

#### 判断是否存在结果 (`Exist`)

`Exist(ctx)` 返回 `(bool, error)`，只读取是否存在第一行，不映射模型。普通查询使用 `SELECT 1 ... LIMIT 1`。指定字段、去重、分组等查询会保留原查询，通过外层查询只取常量和至多一行。`Limit(0)` 返回 `false`，`Offset` 仍然生效。它属于终结方法，成功或失败后都会重置 Stmt。

#### 预览 SQL (`ToSql`)

```go
stmt := engine.Query[*User]().Where(builder.Eq{"id": 42})
query, args, err := stmt.ToSql()
```

查询、更新和删除 Stmt 提供 `ToSql()`。它分别返回 SQL 和绑定参数，占位符已按引擎配置转换。它不会执行 SQL、重置或改变 Stmt。更新和删除的写入条件检查仍在 `Exec` 时执行。插入暂不提供预览，因为生成插入计划可能执行会修改模型的钩子，逐行回填 ID 也可能需要多条 SQL。

原始 SQL 中，占位符转换会把 `?` 视为参数，不解析 SQL 引号或注释。使用 PostgreSQL 的 `$1` 等格式时，字面问号需写成 `??`。问号占位符方言保持原始 SQL 不变。引擎在没有绑定参数时跳过转换。字符串值应优先通过参数传入，避免在 SQL 字符串字面量中直接放置问号。

可通过 `cols := User_Cols()` 获取列名，无需先声明模型实例。`LormCols()` 返回同一个默认对象。辅助类型不导出，但列名方法仍可跨包调用；`WithAlias("u")` 返回独立对象。

### 条件快捷方法

`SelectStmt`、`UpdateStmt`、`DeleteStmt` 均提供 `Eq`、`NotEq`、`Gt`、`Gte`、`Lt`、`Lte`、`In`、`NotIn`、`Like`、`NotLike`、`IsNull`、`IsNotNull`、`Between`。多次调用按 AND 组合，转义和参数绑定与 `Where(builder...)` 一致。大小比较支持有序类型及 `time.Time`，集合条件支持具体类型的切片。

```go
cols := User_Cols()
users, err := repo.QueryStmt().
    Eq(cols.Name(), "Alice").
    Gte(cols.Age(), 18).
    In(cols.ID(), []int64{1, 2, 3}).
    Find(ctx)
```

`Eq(field, nil)` 仍生成绑定 NULL 值的等值条件，不转换为 `IS NULL`；传入切片也不会转换为 IN。请显式使用 `IsNull` 和 `In`。嵌套分组继续使用 `Where(builder.Or{...})` 或 `Where(builder.And{...})`。

#### 查询单条记录 (`Get`)
`Get` 返回 `(model T, err error)`。模型为指针，未查询到记录时返回 `nil, nil`：

```go
var u User
user, err := engine.Query[*User]().
	Where(builder.Eq{u.LormCols().ID(): 42}).
	Get(ctx)
if err != nil {
	return err
}
if user == nil {
	log.Println("未找到该用户")
	return nil
}
```

#### 查询多条记录 (`Find`)
`Find` 返回 `([]T, error)`：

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

### 更新数据 (Update)

#### 类型安全的条件与局部更新

[可运行示例](../example/typed_fields/model_test.go) 使用 `Member` 表模型。调用生成的赋值方法时，Go 检查值类型。`SetFields` 检查这些赋值是否属于当前表。普通表模型也能使用它。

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

查询、更新和删除都支持 `Where(c.AgeGte(18), c.ActiveEq(true))`，多个条件按 AND 分组。条件切片可用 `Where(conditions)` 或 `And(conditions...)`。首个参数为 SQL 字符串时，后续参数仍用作绑定值。

`c.Age()` 返回列名，`c.AgeEq(18)` 返回 `builder.Eq{c.Age(): 18}`。条件支持表别名和 `builder.And`、`builder.Or`。赋值始终使用原始列名。可以与 `Set`、`SetMap` 混用。手动更新需要自行指定条件，不会自动刷新时间或版本。

- 标量支持 Eq、NotEq、In、NotIn。数字、字符串和 time.Time 还支持 Gt、Gte、Lt、Lte、Between。
- 字符串支持 Like、NotLike，通配符由调用方提供。所有列均支持 IsNull 和 IsNotNull。
- 集合可写成 `c.AgeIn(ages...)`。空 In 恒假，空 NotIn 恒真。不要将可能为空的 NotIn 作为更新或删除的唯一限制。

#### 使用 Field[T] 省略列

`Age lorm.Field[int]` 的零值和 `lorm.Unset[int]()` 会让 INSERT 省略该列，SetModel 保留原值。`lorm.Null[int]()` 写 SQL NULL，`lorm.Value(0)` 写整数 0。实例可调用 `Set`、`SetNull`、`Reset`。固定占位符绑定未设置字段会返回 `ErrFieldUnset`。批量插入要求各行实际列一致，不能省略所有列。

新模型中未查询的三态字段保持未设置。普通字段仍会完整写回。JSON 请求使用 `json:",omitzero"` 可省略未设置字段并保留显式 null。带 json 列标签时，使用生成的置空方法写入 SQL NULL。

三态字段不可用作主键、自增、托管时间或版本列。避免指向 Field 的指针、嵌套 Field 和重复的可空包装。

**升级** 同步升级 LORM 和 lormgen，重新生成模型。手写更新钩子的列值对改用 `lorm.ColumnValue[lorm.Table]`。若字段名与生成方法冲突，重命名 Go 字段并用标签保留原列名。

#### 部分更新 (`Set` / `SetMap`)
动态指定列时，可使用 `SetMap` 或 `Set`，避免未赋值字段以零值写回：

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

#### 原子累加与表达式更新
```go
_, err := engine.Update[*User]().
	ID(42).
	Set(c.Age(), builder.Expr("age + 1")).
	Exec(ctx)
```

#### 全模型更新 (`SetModel`)
`SetModel` 会按模型描述符更新普通映射列及已设置的三态字段：

```go
user.Name = "Alice Full"
_, err := engine.Update[*User]().
	ID(user.ID).
	SetModel(user).
	Exec(ctx)
```

> ⚠️ **警告**：`SetModel` 会将结构体中的零值（如 `""`、`0`、`false`）完整写回数据库。该方法不能与 `Set`、`SetMap` 或 `SetFields` 混用。

---

### 删除数据 (Delete)

#### 按主键或条件删除
```go
// 按主键删除
rowsAffected, err := engine.Delete[*User]().
	ID(42).
	Exec(ctx)

// 按条件删除
var u User
rowsAffected, err := engine.Delete[*User]().
	Where(builder.Eq{u.LormCols().Email(): "spam@example.com"}).
	Exec(ctx)
```

---

### 原生 SQL 读写

需要执行模型构建器无法表达的 SQL 时，使用 `Engine.SQL` 读取行，使用 `Engine.Exec` 执行写入。两者都会复用 `ctx` 中已有的事务。

#### 读取数据 (`Engine.SQL`)

`Engine.SQL` 返回标准库的 `*sql.Rows`。调用后必须关闭结果集，并检查迭代错误：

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

#### 使用 LORM 扫描助手

对于已通过 `lormgen` 生成字段映射的模型，可以使用 `ScanModel` 和 `ScanModels` 按列名扫描。单列结果可以使用 `ScanCol` 和 `ScanCols`；这两个方法要求 SQL 结果严格只有一列。

`GetCol`、`FindCols`、`PageCols` 和 `ScanCols` 使用类型断言拒绝 `sql.RawBytes`、`*sql.RawBytes` 及其别名。请使用 `[]byte` 保留字节数据；它与 `sql.RawBytes` 是不同的类型，不会被误拒绝。`ScanCol` 只读取当前行，不关闭结果集；使用 `sql.RawBytes` 时，数据仅在下一次 `Next`、`Scan` 或 `Close` 之前有效。

```go
// ScanModel：读取第一行到模型。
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
// ScanModels：读取全部行到模型切片。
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
// ScanCol：读取第一行的单列值。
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
// ScanCols：读取全部行的单列值。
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

#### 写入数据 (`Engine.Exec`)

`Engine.Exec` 返回标准库的 `sql.Result`，可据此获取受影响行数：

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

> **注意**：原生 SQL 会原样交给数据库驱动执行。请使用参数绑定，不要拼接用户输入；占位符必须匹配所用驱动，例如 MySQL 和 SQLite 使用 `?`，PostgreSQL 使用 `$1`、`$2`。原生写入不受 `Update.Exec` 与 `Delete.Exec` 的全表写保护约束。

---

### 全表写入限制

为防止因代码疏漏执行了无条件的全局更新或删除，`Update.Exec` 与 `Delete.Exec` 会进行静态审查，拦截缺少有效 `WHERE` 条件的调用：

```go
// ❌ 拦截报错: "update statement missing WHERE condition"
_, err := engine.Update[*User]().Set("status", "inactive").Exec(ctx)

// ✅ 确实需要执行全表操作时，必须显式调用 AllowGlobalWrite()
_, err := engine.Update[*User]().
	Set("status", "inactive").
	AllowGlobalWrite().
	Exec(ctx)
```

## 7. 强类型 SQL 构建器

LORM 内置了功能完备的 SQL 构建器（`github.com/yvvlee/lorm/builder`）。配合生成的 `LormCols()` 使用可享受编译期重构保障：

```go
var u User
c := u.LormCols()
```

### 常用条件表达式

| 运算类型 | Go 代码表达式 | 生成的 SQL 片段 |
| :--- | :--- | :--- |
| **等于** | `builder.Eq{c.Email(): "a@b.com"}` | `` `email` = ? `` |
| **不等于** | `builder.NotEq{c.Age(): 0}` | `` `age` <> ? `` |
| **数值比较** | `builder.Gt(c.Age(), 18)`, `builder.Lte(c.Age(), 60)` | `` `age` > ? ``, `` `age` <= ? `` |
| **IN / NOT IN** | `builder.In(c.ID(), []int64{1, 2, 3})` | `` `id` IN (?, ?, ?) `` |
| **空值判断** | `builder.IsNull(c.DeletedAt())`, `builder.IsNotNull(c.Email())` | `` `deleted_at` IS NULL `` |
| **模糊匹配** | `builder.Like(c.Name(), "John%")` | `` `name` LIKE ? `` |
| **PostgreSQL 数组** | `builder.Any("roles", []string{"admin", "editor"})` | `"roles" = ANY(?)` |

`try.TimeRange` 直接绑定 `time.Time`，保留纳秒和时区信息。`CASE` 的条件和值、`UPDATE SET` 的值、`INSERT VALUES` 中的表达式必须生成非空 SQL。传入空 `Or`、`Expr("")` 或 `Expr("  ")` 会返回错误。普通字符串值和 `nil` 值仍正常绑定为参数。

> ⚠️ **关于 `builder.Eq` 的重要说明**：`builder.Eq{field: value}` 始终生成 `field = ?` 并将 `value` 作为一个驱动参数。它**不会**把 `nil` 改写为 `IS NULL`，也不会把切片自动展开为 `IN (...)`。空值判断与集合判断请分别显式使用 `builder.IsNull()` 与 `builder.In()`。

语句的 `Where`、`Having`、`SetMap` 会检查 map 的键。若不同写法加引号后指向同一字段，则返回错误，不执行 SQL。嵌套 `And`、`Or` 中的 `Eq`、`NotEq` 同样检查。

### 复合逻辑组合 (`And` / `Or`)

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

空 `Or{}` 表示没有条件，在外层 `And`、`Or`、`Where` 和 `Having` 中跳过。所有子条件都是 `nil` 或空 `Or` 时，也会跳过整个 `Or` 分组。空 `And{}`、`Eq{}` 和 `NotEq{}` 仍表示恒真。

没有条件与恒真、恒假是不同状态。`In(field, 空切片)` 为恒假，`NotIn(field, 空切片)` 为恒真。组合时按布尔规则化简，例如 `Or{NotIn("id", []int{}), Eq{"status": 1}}` 整体恒真，不能变成 `status = ?`。最终恒真的 `WHERE` 会省略，恒假则保留 `1=0`。`HAVING` 会影响聚合语义，因此只省略空条件，保留恒真和恒假条件。没有有效限制条件的更新和删除仍需显式调用 `AllowGlobalWrite()`。

原始 SQL 只识别独立的 `TRUE`、`FALSE`、`1=1`、`1=0` 常量，不分析任意 SQL 表达式是否恒真。条件构建错误始终返回，不会因其他分支为恒真或恒假而忽略。

### 表别名支持 (`WithAlias`)

涉及关联查询与表别名时，调用 `WithAlias()`：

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

## 8. 分页与单列查询

### 模型结果分页 (`Page`)

`Page(ctx, page, size)` 在单次调用中自动计算总记录数并获取对应页（从 1 开始）：

```go
var u User
users, total, err := engine.Query[*User]().
	Where(builder.Eq{u.LormCols().Status(): "active"}).
	Desc(u.LormCols().ID()).
	Page(ctx, 1, 20) // 第 1 页，每页 20 条

if err != nil {
	return err
}
log.Printf("当前页获取 %d 条 (总记录数: %d)", len(users), total)
```

### 单列值查询 (`GetCol`, `FindCols`, `PageCols`)

这三个方法返回时，结果集已经关闭。字节数据请使用 `[]byte`。

字段排序可以使用 `Asc(columns ...string)` 和 `Desc(columns ...string)`，无需拼接 SQL。两个方法都会转义字段名，也支持 `u.id` 这样的带别名字段。多次调用按顺序追加，例如 `Desc(c.CreatedAt()).Asc(c.ID())` 表示先按创建时间降序，再按 ID 升序。每次可以传多个字段，不传参数则不追加排序。查询、更新和删除语句均提供这两个方法，但更新和删除排序仍需数据库支持。SQL 表达式继续使用 `OrderBy("COALESCE(score, 0) DESC")`。

标识符中的引号必须完整配对。已加引号的 `"a.b"` 会作为一个字段保留。`Asc("\"name\" DESC")` 这样的错误输入会立即 panic。

当只查询单列标量或聚合值时，无需声明结构体，直接使用泛型列提取方法：

```go
var u User
c := u.LormCols()

// 1. 获取单行单列值
count, ok, err := engine.Query[*User]().
	Select("COUNT(1)").
	GetCol[int64](ctx)

// 2. 获取多行单列切片
ids, err := engine.Query[*User]().
	Select(c.ID()).
	Where(builder.Gt(c.Age(), 21)).
	FindCols[int64](ctx)

// 3. 分页获取单列数据
pageIDs, total, err := engine.Query[*User]().
	Select(c.ID()).
	Asc(c.ID()).
	PageCols[int64](ctx, 1, 50)
```

> **注意**：单列终结方法要求 SQL 结果严格只有一列，若查询结果包含多列将直接返回错误。

---

## 9. 事务管理与并发控制

### 上下文透明事务 (`Engine.TX`)

LORM 提供声明式事务支持。所有接收事务 `ctx` 的仓储或引擎操作，均会自动加入当前事务：

```go
err := engine.TX(ctx, func(txCtx context.Context) error {
	_, err := engine.Insert[*User]().
		AddModel(&User{Name: "User 1", Email: "u1@example.com"}).
		Exec(txCtx)
	if err != nil {
		return err // 自动触发 ROLLBACK
	}

	_, err = engine.Insert[*User]().
		AddModel(&User{Name: "User 2", Email: "u2@example.com"}).
		Exec(txCtx)
	return err // 返回 nil 自动触发 COMMIT
})
```

创建事务的最外层 `TX` 或 `TXWithOptions` 负责在退出时清理尚未结束的事务。回调返回错误、发生 panic 或调用 `runtime.Goexit()` 时都会回滚。panic 会继续向外传播；`Goexit()` 仍会结束当前 goroutine。事务清理在退出时完成，无需等待 `engine.Close()`。已完成提交或回滚时不会重复向数据库发送回滚操作。

### 嵌套事务支持

若在已持有事务的 `context` 下再次调用 `Engine.TX`，LORM 会自动复用当前事务会话，而不会重复开启底层物理事务。

### 事务选项配置 (`TXWithOptions`)

```go
opts := &sql.TxOptions{
	Isolation: sql.LevelSerializable,
	ReadOnly:  false,
}

err := engine.TXWithOptions(ctx, opts, func(txCtx context.Context) error {
	// 以 SERIALIZABLE 隔离级别执行
	return nil
})
```

### 悲观行锁 (`FOR UPDATE`)

在事务中调用 Repository 的 `Lock` 或 `LockByField` 方法：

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

> **说明**：行级锁必须在活跃事务中（`Engine.TX`）调用。非事务环境下数据库会在语句执行后立即释放锁，因此 LORM 会直接返回错误。

### 乐观锁版本控制 (`version`)

在模型至少 32 位的内置整数类型字段上标注 `version` tag。8 位和 16 位整数会在生成阶段报错：

```go
type Product struct {
	lorm.UnimplementedTable
	ID      int64 `lorm:"id,primary_key,auto_increment"`
	Stock   int   `lorm:"stock"`
	Version int64 `lorm:"version"`
}
```

通过 `Update.SetModel(product)` 更新时：
1. LORM 会自动生成：`UPDATE products SET stock = ?, version = version + 1 WHERE id = ? AND version = ?`。
2. 若版本号已被其他并发操作修改，`rowsAffected` 为 `0`，可据此识别并发冲突。

---

## 10. 整洁架构与 Repository 最佳实践

`lorm.Repository[T]` 封装了常用的单表数据访问方法（`Get`、`GetByField`、`Lock`、`Exist`、`Insert`、`InsertAll`、`Update`、`UpdateMap`、`Delete`、`DeleteByField`）。

使用 `QueryStmt()`、`InsertStmt()`、`UpdateStmt()`、`DeleteStmt()` 为仓库模型构建自定义语句。每次调用返回独立的语句对象，不会执行 SQL。

### 推荐的 Repository 落地结构

```go
package repository

import (
  "context"
  "github.com/yvvlee/lorm"
  "github.com/yvvlee/lorm/builder"
  "yourproject/model"
)

// 1. 面向领域层定义清晰的接口
type UserRepository interface {
  Get(ctx context.Context, id any) (*model.User, error)
  Insert(ctx context.Context, user *model.User) (int64, error)
  Update(ctx context.Context, user *model.User) (int64, error)
  FindAdults(ctx context.Context, page, size uint64) ([]*model.User, uint64, error)
}

// 2. 仓储实现结构体内嵌泛型基类
type UserRepositoryImpl struct {
  *lorm.Repository[*model.User]
}

var _ UserRepository = (*UserRepositoryImpl)(nil)

func NewUserRepository(engine *lorm.Engine) *UserRepositoryImpl {
  return &UserRepositoryImpl{
    Repository: engine.Repository[*model.User](),
  }
}

// 3. 实现自定义业务查询方法
func (r *UserRepositoryImpl) FindAdults(ctx context.Context, page, size uint64) ([]*model.User, uint64, error) {
  var u model.User
  return r.QueryStmt().
    Where(builder.Gte(u.LormCols().Age(), 18)).
    Desc(u.LormCols().ID()).
    Page(ctx, page, size)
}
```

---

## 11. 自定义投影模型与复杂 JOIN

当查询结果涉及多表聚合或不属于任何单一数据表时，嵌入 `lorm.UnimplementedModel`：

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

运行 `lormgen` 生成扫描器后，编写显式 Join 查询：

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

## 12. 自定义字段类型与 JSON 序列化

### 内置 JSON 字段支持

在结构体或切片字段的 tag 中加入 `,json`：

```go
type Address struct {
	City    string `json:"city"`
	Street  string `json:"street"`
	ZipCode string `json:"zip_code"`
}

type Customer struct {
	lorm.UnimplementedTable
	ID      int64    `lorm:"id,primary_key,auto_increment"`
	Address Address  `lorm:"address,json"` // 自动在 DB 中存为 JSON 字符串/二进制
	Tags    []string `lorm:"tags,json"`    // 自动存为 JSON 数组
}
```

标记 `json` 的字段统一使用 `JSONMarshal` 和 `JSONUnmarshal`，包括指针字段。字段自身的数据库转换接口（`sql.Scanner`、`driver.Valuer`）不会被调用。需要使用这些接口时，不要标记 `json`。使用默认 JSON 编解码器时，可实现 `json.Marshaler`、`json.Unmarshaler` 自定义 JSON 格式。

默认使用标准库 `encoding/json`。如果应用对 JSON 字段的吞吐量敏感，可以在创建
`Engine` 或并发访问开始前，将两个函数变量替换为兼容实现（例如 Sonic）：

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

替换应在程序初始化阶段一次性完成，避免运行期间修改函数变量造成数据竞争。

### 自定义类型转换 (`ScannerValuer`)

若字段需特殊自定义编解码，只需让类型实现标准库 `driver.Valuer` 与 `sql.Scanner` 接口：

```go
package customtype

import (
	"database/sql/driver"
	"strings"
	"github.com/yvvlee/lorm"
)

type StringSlice []string

// 编译期接口约束断言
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

## 13. Statement 生命周期与最佳实践

1. **轻量构建与单次使用**：语句构建器（`Query`、`Insert`、`Update`、`Delete`）为轻量结构体，每次执行数据库操作应创建全新链条。
2. **并发非线程安全**：语句构建器在构造过程中为可变对象，**禁止**跨 Goroutine 共享同一个 statement 实例。
3. **条件派生与克隆**：若需从基础查询条件派生不同的子查询，使用 `.Clone()`：
   ```go
   baseQuery := engine.Query[*User]().Where(builder.Eq{u.LormCols().Status(): "active"})
   adminQuery := baseQuery.Clone().Where(builder.Eq{u.LormCols().Role(): "admin"})
   ```
4. **统一使用强类型列名**：优先使用 `u.LormCols().FieldName()`，减少手写列名，并在重新生成代码后检查字段引用。

## 使用已有连接池

可以通过 `lorm.NewEngineWithDB(ctx, db, driverName, options...)` 包装已有的 `*sql.DB`。传入 nil 会返回错误。该函数不主动 Ping；SQLite 会查询版本以检测方言能力。构造失败不会关闭传入的连接池，成功后 `Engine.Close()` 会关闭该共享连接池。`Engine.DB()` 返回原连接池，可用于读取 Stats。


### 配置和 SQL 构建边界

- `WithMaxOpenConns(0)`、`WithConnMaxLifetime(0)`、`WithConnMaxIdleTime(0)` 会明确清除对应限制；不传选项则保留现有连接池设置。`nil` 选项会返回带选项下标的错误。
- `WithIgnoreStrategy` 可以覆盖方言默认的插入忽略策略。重复调用 `Ignore()` 不会重复追加 SQL。
- Repository 必须通过 Engine 的工厂方法创建，零值不可用。自定义仓库通过 `Engine()` 访问关联的 Engine。
- `Eq`、`NotEq` 支持 SELECT 子查询并自动加括号。必需子句的空表达式会在 `ToSql()` 返回错误；`Where(nil)` 仍表示不添加条件。
- INSERT 每行的值数量必须一致；指定列名时必须与列数一致。未指定列名的 `Values()` 保留 MySQL 空行插入语法，其他数据库需要自行使用其默认值插入语法。

### 生成器的文件规则

递归扫描会跳过 `vendor`、`testdata`、点号或下划线开头的目录。仍可显式指定这些目录或文件。其他工具生成的 Go 文件可以作为模型来源；Lorm 生成文件按文件头或当前配置的后缀排除。

生成文件写回模型源文件所在目录。元数据中的 `Path` 只记录文件名，生成内容不依赖启动目录。文件后缀不能包含路径分隔符。生成前检查全部目标，拒绝覆盖非 Lorm 文件；内容未变时保留修改时间，内容有变时通过同目录临时文件替换。模型声明被移除时会提示检查旧生成文件，不自动删除。
