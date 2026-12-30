# ORM CRUD Benchmarks

[English README](../../README.md) | [中文 README](../../README_ZH.md) | [Usage Guide](../../docs/usage.md)

This benchmark suite compares basic CRUD paths across:

- `lorm`
- `gorm`
- `xorm`
- `ent`

The suite lives in its own Go module so it does not modify the root project's
`go.mod`.

## Covered Operations

- Create one row
- Read one row by primary key
- Read one row by primary key with complex JSON field deserialization
- Update one row by primary key
- Delete one row by primary key
- Create 100 rows
- Read 100 rows
- Read 100 rows with complex JSON field deserialization
- Update 100 rows
- Delete 100 rows

## Database Backends

By default the suite uses SQLite with a fresh temp database file per benchmark
case.

Other supported backends:

- `ORMCRUD_DB=mysql`
- `ORMCRUD_DB=postgres`

All backends use the same benchmark schema:

- table: `bench_users`
- integer auto-increment primary key
- indexed `name`
- unique `email`
- nullable scalar fields such as `alias`, `age_p`, `active_p`
- non-null JSON-style fields such as `tags`, `meta`, `profile`, `contacts`

Update benchmarks explicitly write `updated_at` so ORM-specific auto timestamp
behavior does not change the measured field set. Update and delete benchmarks
also check the affected row count where the ORM exposes it.

## Run

SQLite, the default backend:

```bash
cd benchmarks/orm-crud
CGO_ENABLED=1 go test -bench . -benchmem
```

MySQL:

```bash
cd benchmarks/orm-crud
ORMCRUD_DB=mysql go test -bench . -benchmem
```

PostgreSQL:

```bash
cd benchmarks/orm-crud
ORMCRUD_DB=postgres go test -bench . -benchmem
```

To regenerate ent code:

```bash
cd benchmarks/orm-crud
go generate ./ent
```

## Native SQL baseline and isolated benchmarks

The four read benchmarks (`ReadByID`, `ReadByIDComplex`, `BatchRead100`, and
`BatchRead100Complex`) also include a `sql` sub-benchmark. It uses `database/sql`
directly with the same fields and JSON conversion types as LORM. Single-row
reads return one model; batch reads collect model pointers in a slice.
Database setup, seed inserts, and construction of the native SQL are outside the
timer. These cases measure an application using fixed SQL, without ORM query
construction or model mapping. They support the same three backends as the ORM
cases. Native write baselines are not included.

```bash
cd benchmarks/orm-crud
CGO_ENABLED=1 go test -run '^$' -bench '^Benchmark(ReadByID|ReadByIDComplex|BatchRead100|BatchRead100Complex)/(sql|lorm)$' -benchmem -count=5
```

For isolated costs, run these from the repository root:

```bash
go test -run '^$' -bench '^Benchmark(SelectSQL|ScanModelsDefaultColumns|InsertPlanBatch)$' -benchmem -count=5 .
go test -run '^$' -bench '^BenchmarkPlaceholders(Array|Strings)$' -benchmem -count=5 ./builder
```

- `SelectSQL` includes statement construction, default projection, quoting, and
  placeholder conversion for MySQL and PostgreSQL, without database I/O.
- `ScanModelsDefaultColumns` measures the generated ordered scanner for 1, 100,
  and 1000 rows, including nullable, decimal, and JSON fields. A scripted driver
  removes server and network variability; its query/row overhead remains timed.
- `InsertPlanBatch` measures plan allocation and validation for 1, 100, and 1000
  models, including resetting the fixture models before each operation. It
  excludes SQL rendering and database I/O.
- The placeholder benchmarks repeat a fixed input size of 1, 10, 100, or 1000
  parameters with `b.Loop()`, and report allocations per operation.

## Latest Results (December 30, 2026)

LORM v1.2.2 (`4df1efd`) recorded the lowest median time in 22 of 30 CRUD cases,
the fewest allocated bytes in 23, and the fewest allocations in all 30.
Each database contributes ten cases. Ties count as first place. The four ORMs
compete for rank. Native SQL provides a separate reference for reads.

### Summary

| Database | Lowest ns/op | Lowest B/op | Lowest allocs/op |
| --- | ---: | ---: | ---: |
| SQLite | 7/10 | 7/10 | 10/10 |
| MySQL | 7/10 | 9/10 | 10/10 |
| PostgreSQL | 8/10 | 7/10 | 10/10 |

### Method and reproduction

All 396 CRUD measurements passed. Each table entry is the median of three
300 ms runs. Batch values cover the entire 100-row operation. The suite ran
serially in its default order, with one Go test process per database.
The SQLite results come from the run after both database servers had started.

- LORM v1.2.2, Go 1.27.5, `darwin/arm64`, Apple M1 Pro
- SQLite driver `github.com/mattn/go-sqlite3 v1.14.52`
- MySQL 9.7.0 and PostgreSQL 18.6

Run from this directory with the local MySQL and PostgreSQL servers ready.
The previous report used one-second runs, separate processes for each ORM
and a rotating execution order. These changes limit comparisons across reports.
Small timing differences may reflect run-to-run variation.

```bash
set -e
for backend in mysql postgres sqlite; do
  ORMCRUD_DB="$backend" CGO_ENABLED=1 go test -run '^$' -bench . -benchmem -benchtime=300ms -count=3 .
done
```

### SQLite

`ns/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **265,535** | 286,435 | 304,732 | 277,183 | — | 1 |
| ReadByID | **21,433** | 25,054 | 31,396 | 27,086 | 18,232 | 1 |
| ReadByIDComplex | **23,903** | 27,449 | 34,102 | 29,547 | 20,642 | 1 |
| UpdateByID | 268,253 | 241,161 | **226,390** | 246,977 | — | 4 |
| DeleteByID | **224,946** | 245,159 | 240,938 | 231,278 | — | 1 |
| BatchCreate100 | **1,167,003** | 1,317,086 | 3,164,984 | 1,518,298 | — | 1 |
| BatchRead100 | **536,920** | 750,872 | 930,929 | 591,262 | 517,998 | 1 |
| BatchRead100Complex | **788,020** | 997,558 | 1,194,751 | 841,148 | 761,679 | 1 |
| BatchUpdate100 | 414,579 | 423,676 | **398,352** | 408,725 | — | 3 |
| BatchDelete100 | 578,579 | 604,998 | **548,600** | 583,760 | — | 2 |

`B/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **5,513** | 10,901 | 6,796 | 7,584 | — | 1 |
| ReadByID | 7,456 | **7,443** | 11,557 | 9,064 | 3,143 | 2 |
| ReadByIDComplex | 8,493 | **8,491** | 12,714 | 10,096 | 4,178 | 2 |
| UpdateByID | **6,918** | 11,948 | 9,560 | 14,219 | — | 1 |
| DeleteByID | **1,206** | 5,736 | 2,833 | 1,941 | — | 1 |
| BatchCreate100 | 367,465 | **355,198** | 1,475,243 | 695,965 | — | 2 |
| BatchRead100 | **215,880** | 306,152 | 489,915 | 265,977 | 181,339 | 1 |
| BatchRead100Complex | **321,219** | 412,195 | 609,621 | 372,109 | 286,531 | 1 |
| BatchUpdate100 | **19,190** | 23,413 | 25,861 | 25,653 | — | 1 |
| BatchDelete100 | **13,083** | 17,745 | 23,989 | 19,248 | — | 1 |

`allocs/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **107** | 154 | 126 | 165 | — | 1 |
| ReadByID | **122** | 147 | 287 | 226 | 92 | 1 |
| ReadByIDComplex | **129** | 154 | 294 | 233 | 99 | 1 |
| UpdateByID | **109** | 150 | 209 | 325 | — | 1 |
| DeleteByID | **24** | 65 | 51 | 41 | — | 1 |
| BatchCreate100 | **6,336** | 7,092 | 49,562 | 11,475 | — | 1 |
| BatchRead100 | **4,415** | 6,038 | 11,370 | 6,323 | 4,282 | 1 |
| BatchRead100Complex | **5,501** | 7,126 | 12,459 | 7,410 | 5,367 | 1 |
| BatchUpdate100 | **211** | 350 | 402 | 274 | — | 1 |
| BatchDelete100 | **128** | 269 | 261 | 158 | — | 1 |

### MySQL

`ns/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | 819,804 | 1,031,453 | 809,665 | **786,917** | — | 3 |
| ReadByID | **333,749** | 335,932 | 337,980 | 338,485 | 339,370 | 1 |
| ReadByIDComplex | **336,423** | 336,515 | 346,577 | 341,075 | 331,536 | 1 |
| UpdateByID | **794,485** | 1,003,099 | 817,077 | 1,331,676 | — | 1 |
| DeleteByID | **742,220** | 947,049 | 785,457 | 743,257 | — | 1 |
| BatchCreate100 | **5,826,224** | 9,186,781 | 10,391,089 | 7,988,900 | — | 1 |
| BatchRead100 | **1,076,796** | 1,378,949 | 1,619,836 | 1,302,977 | 968,946 | 1 |
| BatchRead100Complex | **1,585,535** | 1,892,142 | 2,029,919 | 1,702,458 | 1,251,108 | 1 |
| BatchUpdate100 | 5,025,649 | 5,071,977 | **4,990,141** | 6,228,823 | — | 2 |
| BatchDelete100 | 3,339,763 | 4,081,432 | 3,424,316 | **3,012,609** | — | 2 |

`B/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **6,901** | 11,128 | 7,793 | 8,954 | — | 1 |
| ReadByID | **7,284** | 7,336 | 11,102 | 9,418 | 2,979 | 1 |
| ReadByIDComplex | **7,836** | 7,900 | 11,939 | 10,553 | 3,540 | 1 |
| UpdateByID | **8,737** | 13,710 | 11,109 | 16,318 | — | 1 |
| DeleteByID | **1,259** | 5,759 | 2,887 | 1,996 | — | 1 |
| BatchCreate100 | 550,254 | **537,851** | 1,581,140 | 873,400 | — | 2 |
| BatchRead100 | **168,518** | 258,104 | 434,223 | 276,461 | 134,278 | 1 |
| BatchRead100Complex | **228,129** | 318,518 | 520,906 | 391,144 | 193,639 | 1 |
| BatchUpdate100 | **28,569** | 32,738 | 35,017 | 35,004 | — | 1 |
| BatchDelete100 | **20,786** | 25,385 | 31,677 | 26,936 | — | 1 |

`allocs/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **120** | 158 | 127 | 175 | — | 1 |
| ReadByID | **90** | 116 | 229 | 202 | 60 | 1 |
| ReadByIDComplex | **97** | 123 | 236 | 209 | 67 | 1 |
| UpdateByID | **135** | 173 | 224 | 318 | — | 1 |
| DeleteByID | **27** | 66 | 54 | 44 | — | 1 |
| BatchCreate100 | **8,713** | 9,439 | 49,531 | 13,231 | — | 1 |
| BatchRead100 | **3,390** | 5,009 | 10,517 | 6,104 | 3,260 | 1 |
| BatchRead100Complex | **4,483** | 6,107 | 11,613 | 7,198 | 4,349 | 1 |
| BatchUpdate100 | **241** | 378 | 420 | 301 | — | 1 |
| BatchDelete100 | **133** | 272 | 266 | 163 | — | 1 |

### PostgreSQL

`ns/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | 830,411 | 1,032,625 | 823,203 | **811,765** | — | 3 |
| ReadByID | **161,671** | 175,097 | 177,236 | 170,719 | 170,204 | 1 |
| ReadByIDComplex | **167,465** | 182,671 | 178,347 | 175,311 | 177,086 | 1 |
| UpdateByID | **740,208** | 999,913 | 959,141 | 968,209 | — | 1 |
| DeleteByID | **566,742** | 1,049,253 | 805,186 | 801,476 | — | 1 |
| BatchCreate100 | **2,698,685** | 3,032,814 | 6,124,700 | 3,697,807 | — | 1 |
| BatchRead100 | **744,548** | 1,761,603 | 1,220,995 | 865,893 | 1,395,319 | 1 |
| BatchRead100Complex | **1,095,752** | 2,038,206 | 1,535,090 | 1,260,396 | 1,645,755 | 1 |
| BatchUpdate100 | **1,145,107** | 1,417,168 | 1,444,739 | 1,252,407 | — | 1 |
| BatchDelete100 | 1,054,312 | 961,500 | **779,525** | 787,549 | — | 4 |

`B/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **7,169** | 11,883 | 9,327 | 8,857 | — | 1 |
| ReadByID | 7,616 | **7,473** | 11,849 | 9,565 | 3,103 | 2 |
| ReadByIDComplex | 8,454 | **8,343** | 12,962 | 10,970 | 3,934 | 2 |
| UpdateByID | **8,387** | 12,844 | 11,860 | 15,636 | — | 1 |
| DeleteByID | **1,213** | 5,701 | 2,976 | 1,896 | — | 1 |
| BatchCreate100 | 808,433 | **793,758** | 2,014,428 | 1,133,422 | — | 2 |
| BatchRead100 | **208,908** | 298,396 | 465,855 | 316,466 | 173,602 | 1 |
| BatchRead100Complex | **296,102** | 386,127 | 580,529 | 458,653 | 260,960 | 1 |
| BatchUpdate100 | **43,601** | 47,441 | 55,040 | 49,833 | — | 1 |
| BatchDelete100 | **37,031** | 40,912 | 50,146 | 43,172 | — | 1 |

`allocs/op`

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **105** | 146 | 167 | 174 | — | 1 |
| ReadByID | **104** | 129 | 260 | 216 | 73 | 1 |
| ReadByIDComplex | **111** | 136 | 267 | 223 | 80 | 1 |
| UpdateByID | **108** | 143 | 247 | 322 | — | 1 |
| DeleteByID | **23** | 60 | 57 | 39 | — | 1 |
| BatchCreate100 | **7,576** | 8,327 | 53,255 | 14,010 | — | 1 |
| BatchRead100 | **3,819** | 5,439 | 10,562 | 6,629 | 3,685 | 1 |
| BatchRead100Complex | **4,912** | 6,538 | 11,661 | 7,725 | 4,781 | 1 |
| BatchUpdate100 | **236** | 371 | 652 | 407 | — | 1 |
| BatchDelete100 | **143** | 279 | 482 | 270 | — | 1 |

### Where and ToSql comparison

This separate test measured query construction and SQL rendering with the pgx
dialect, without database I/O. Each version ran five times in alternating
order, with a 300 ms window per case. Values are medians. Raw SQL and the
single predicate use one filter. The other calls use the same three filters.
The v1.2.1 implementation ignored the last two arguments of `Where(a, b, c)`,
so that case only has a v1.2.2 result.

| Call | v1.2.1 ns/op | v1.2.2 ns/op | Time change | B/op (v1.2.1 → v1.2.2) | allocs/op (v1.2.1 → v1.2.2) |
| --- | ---: | ---: | ---: | ---: | ---: |
| `Where("age >= ?", 18)` | 506.2 | 509.4 | +0.6% | 1,144 → 1,144 | 21 → 21 |
| `Where(a)` | 561.9 | 564.1 | +0.4% | 1,224 → 1,224 | 23 → 23 |
| `And(a, b, c)` | 1,511.0 | 1,499.0 | -0.8% | 2,896 → 2,896 | 48 → 48 |
| `Where(a).Where(b).Where(c)` | 1,460.0 | 1,479.0 | +1.3% | 2,864 → 2,864 | 46 → 46 |
| `Where(a, b, c)` | — | 1,545.0 | — | — → 2,928 | — → 49 |
