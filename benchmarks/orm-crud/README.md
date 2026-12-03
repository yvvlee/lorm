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

## Latest Results (December 3, 2026)

All 396 measurements passed. Each value below is the median of three independent
rounds, with a 1-second timing window per benchmark. All processes ran serially;
each ORM used a separate process, with the order rotated each round. Database
setup and cleanup were excluded from timing. Each case used a fresh temporary
database. Containers were not restarted between runs; existing host services
remained running.

Environment:

- OS/architecture: `darwin/arm64`
- CPU: Apple M1 Pro
- Go: `go1.27.4`
- SQLite driver: `github.com/mattn/go-sqlite3 v1.14.52`
- MySQL: `9.7.0`
- PostgreSQL: `18.6`

Before each MySQL/PostgreSQL ORM process, a successful `SELECT 1` readiness
check was followed by a 10-second settling period, outside benchmark timing.
SQLite requires no container readiness check.

To reproduce this run, use the Bash command below from this directory. It starts each
server if needed, verifies a SQL query before each ORM process, and allows a
10-second settling period. These steps happen before `go test`, so they are not
included in benchmark timing. The delay is not a workload/cache warm-up and does
not guarantee an idle server. Container names and credentials match the default
local benchmark configuration. Existing containers are not restarted.

```bash
set -e

wait_for_database() {
  local backend=$1
  shift
  for attempt in {1..60}; do
    if "$@" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  echo "Database readiness check failed: $backend" >&2
  return 1
}

prepare_backend() {
  case "$1" in
    sqlite) return 0 ;;
    mysql)
      docker start mysql >/dev/null
      wait_for_database mysql docker exec mysql mysql --protocol=TCP -h 127.0.0.1 -uroot -p123456 -e 'SELECT 1'
      ;;
    postgres)
      docker start postgres >/dev/null
      wait_for_database postgres docker exec -e PGPASSWORD=123456 postgres psql -h 127.0.0.1 -U postgres -d postgres -v ON_ERROR_STOP=1 -c 'SELECT 1'
      ;;
    *) echo "Unknown backend: $1" >&2; return 1 ;;
  esac
  sleep 10
}

orms=(lorm gorm xorm ent sql)
for backend in sqlite mysql postgres; do
  for round in 0 1 2; do
    for offset in 0 1 2 3 4; do
      orm=${orms[$(((round + offset) % 5))]}
      prepare_backend "$backend"
      ORMCRUD_DB="$backend" CGO_ENABLED=1 go test -run '^$' -bench "/${orm}$" -benchmem -benchtime=1s -count=1 -timeout=15m
    done
  done
done
```

### Summary

Counts below show cases where LORM has the lowest value among the four ORMs.
Ties count as first place. The native SQL read baseline is excluded from ORM rankings.

| Database | Lowest ns/op | Lowest B/op | Lowest allocs/op |
| --- | ---: | ---: | ---: |
| sqlite | 5/10 | 7/10 | 10/10 |
| mysql | 5/10 | 9/10 | 10/10 |
| postgres | 7/10 | 7/10 | 10/10 |

### SQLite

`ns/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | 290,151 | 326,472 | 296,990 | **274,382** | — | 2 |
| ReadByID | **20,747** | 25,460 | 30,324 | 26,260 | 17,604 | 1 |
| ReadByIDComplex | **22,903** | 27,270 | 33,092 | 28,542 | 19,752 | 1 |
| UpdateByID | 285,200 | 272,557 | **252,635** | 258,959 | — | 4 |
| DeleteByID | 260,248 | 262,025 | **240,360** | 255,746 | — | 3 |
| BatchCreate100 | **1,254,397** | 1,374,788 | 3,106,019 | 1,588,841 | — | 1 |
| BatchRead100 | **527,055** | 752,500 | 911,274 | 592,842 | 509,091 | 1 |
| BatchRead100Complex | **779,036** | 1,008,535 | 1,163,844 | 846,985 | 745,541 | 1 |
| BatchUpdate100 | 417,272 | 428,315 | **402,086** | 406,500 | — | 3 |
| BatchDelete100 | 615,518 | 634,243 | 754,968 | **607,657** | — | 2 |

`B/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **5,532** | 10,901 | 6,810 | 7,602 | — | 1 |
| ReadByID | 7,449 | **7,443** | 11,543 | 9,060 | 3,139 | 2 |
| ReadByIDComplex | 8,486 | **8,485** | 12,704 | 10,088 | 4,174 | 2 |
| UpdateByID | **6,936** | 11,962 | 9,575 | 14,298 | — | 1 |
| DeleteByID | **1,207** | 5,736 | 2,833 | 1,943 | — | 1 |
| BatchCreate100 | 368,198 | **356,098** | 1,477,466 | 697,105 | — | 2 |
| BatchRead100 | **215,589** | 305,923 | 489,209 | 265,973 | 181,120 | 1 |
| BatchRead100Complex | **320,749** | 412,094 | 608,804 | 372,171 | 286,243 | 1 |
| BatchUpdate100 | **19,188** | 23,427 | 25,852 | 25,655 | — | 1 |
| BatchDelete100 | **13,081** | 17,739 | 23,985 | 19,248 | — | 1 |

`allocs/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **108** | 155 | 127 | 166 | — | 1 |
| ReadByID | **122** | 147 | 287 | 226 | 92 | 1 |
| ReadByIDComplex | **129** | 154 | 294 | 233 | 99 | 1 |
| UpdateByID | **110** | 151 | 210 | 326 | — | 1 |
| DeleteByID | **24** | 66 | 51 | 41 | — | 1 |
| BatchCreate100 | **6,341** | 7,097 | 49,574 | 11,483 | — | 1 |
| BatchRead100 | **4,412** | 6,037 | 11,365 | 6,323 | 4,280 | 1 |
| BatchRead100Complex | **5,497** | 7,126 | 12,453 | 7,409 | 5,364 | 1 |
| BatchUpdate100 | **212** | 351 | 403 | 275 | — | 1 |
| BatchDelete100 | **128** | 269 | 261 | 158 | — | 1 |

### MySQL

`ns/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | 1,018,557 | 1,235,534 | **927,836** | 1,020,850 | — | 2 |
| ReadByID | **340,638** | 343,574 | 358,787 | 362,558 | 344,020 | 1 |
| ReadByIDComplex | **345,680** | 348,600 | 358,587 | 359,541 | 344,275 | 1 |
| UpdateByID | **1,013,887** | 1,139,664 | 1,018,601 | 1,382,811 | — | 1 |
| DeleteByID | 959,663 | 1,209,540 | **946,371** | 989,371 | — | 2 |
| BatchCreate100 | **8,199,464** | 8,801,430 | 8,879,960 | 8,418,599 | — | 1 |
| BatchRead100 | 2,383,028 | 2,099,145 | 2,315,059 | **2,046,038** | 1,099,137 | 4 |
| BatchRead100Complex | **2,523,970** | 2,671,967 | 3,453,823 | 2,681,581 | 1,602,308 | 1 |
| BatchUpdate100 | 5,698,050 | 5,944,318 | 5,808,724 | **5,697,007** | — | 2 |
| BatchDelete100 | 4,513,705 | 5,207,487 | 4,476,493 | **4,444,752** | — | 3 |

`B/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **6,940** | 11,191 | 7,807 | 8,990 | — | 1 |
| ReadByID | **7,276** | 7,329 | 11,107 | 9,421 | 2,980 | 1 |
| ReadByIDComplex | **7,838** | 7,893 | 11,937 | 10,546 | 3,538 | 1 |
| UpdateByID | **8,790** | 13,817 | 11,162 | 16,500 | — | 1 |
| DeleteByID | **1,262** | 5,740 | 2,889 | 2,002 | — | 1 |
| BatchCreate100 | 551,470 | **537,328** | 1,578,667 | 873,669 | — | 2 |
| BatchRead100 | **168,257** | 258,372 | 433,806 | 276,213 | 134,102 | 1 |
| BatchRead100Complex | **228,010** | 318,639 | 520,609 | 391,151 | 193,588 | 1 |
| BatchUpdate100 | **28,569** | 32,790 | 34,973 | 35,013 | — | 1 |
| BatchDelete100 | **20,775** | 25,380 | 31,674 | 26,936 | — | 1 |

`allocs/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **124** | 162 | 131 | 179 | — | 1 |
| ReadByID | **90** | 116 | 229 | 202 | 60 | 1 |
| ReadByIDComplex | **97** | 123 | 236 | 209 | 67 | 1 |
| UpdateByID | **139** | 178 | 227 | 324 | — | 1 |
| DeleteByID | **27** | 66 | 54 | 45 | — | 1 |
| BatchCreate100 | **8,735** | 9,471 | 49,572 | 13,268 | — | 1 |
| BatchRead100 | **3,388** | 5,012 | 10,514 | 6,102 | 3,258 | 1 |
| BatchRead100Complex | **4,482** | 6,108 | 11,611 | 7,198 | 4,349 | 1 |
| BatchUpdate100 | **241** | 378 | 420 | 301 | — | 1 |
| BatchDelete100 | **133** | 272 | 266 | 163 | — | 1 |

### PostgreSQL

`ns/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **1,001,632** | 1,568,542 | 1,029,638 | 1,016,213 | — | 1 |
| ReadByID | **175,089** | 175,557 | 184,341 | 178,251 | 176,518 | 1 |
| ReadByIDComplex | **168,532** | 179,623 | 176,683 | 171,078 | 176,304 | 1 |
| UpdateByID | **1,085,911** | 1,384,987 | 1,457,063 | 1,828,850 | — | 1 |
| DeleteByID | 1,080,122 | 1,634,864 | 1,006,832 | **998,425** | — | 3 |
| BatchCreate100 | **7,501,934** | 7,524,990 | 8,086,678 | 7,740,227 | — | 1 |
| BatchRead100 | **848,569** | 2,257,351 | 1,345,703 | 934,096 | 1,873,608 | 1 |
| BatchRead100Complex | **1,181,550** | 2,440,759 | 1,727,187 | 1,289,186 | 2,030,984 | 1 |
| BatchUpdate100 | 1,426,307 | 1,881,131 | 1,787,292 | **1,334,312** | — | 2 |
| BatchDelete100 | 1,296,893 | 1,814,404 | **1,185,373** | 1,289,637 | — | 3 |

`B/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **7,207** | 11,911 | 9,208 | 8,752 | — | 1 |
| ReadByID | 7,606 | **7,459** | 11,840 | 9,562 | 3,098 | 2 |
| ReadByIDComplex | 8,441 | **8,319** | 12,954 | 10,946 | 3,936 | 2 |
| UpdateByID | **8,431** | 12,863 | 11,960 | 15,907 | — | 1 |
| DeleteByID | **1,215** | 5,698 | 2,978 | 1,901 | — | 1 |
| BatchCreate100 | 809,382 | **794,949** | 2,021,142 | 1,134,305 | — | 2 |
| BatchRead100 | **208,658** | 298,291 | 465,722 | 316,429 | 173,268 | 1 |
| BatchRead100Complex | **295,907** | 386,060 | 580,295 | 458,896 | 260,701 | 1 |
| BatchUpdate100 | **43,627** | 47,504 | 54,946 | 49,867 | — | 1 |
| BatchDelete100 | **37,074** | 40,961 | 50,174 | 43,203 | — | 1 |

`allocs/op`:

| Benchmark | lorm | gorm | xorm | ent | sql | LORM rank |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Create | **108** | 150 | 171 | 178 | — | 1 |
| ReadByID | **104** | 129 | 260 | 216 | 73 | 1 |
| ReadByIDComplex | **111** | 136 | 267 | 223 | 80 | 1 |
| UpdateByID | **111** | 147 | 254 | 327 | — | 1 |
| DeleteByID | **23** | 60 | 57 | 40 | — | 1 |
| BatchCreate100 | **7,582** | 8,337 | 53,273 | 14,020 | — | 1 |
| BatchRead100 | **3,816** | 5,439 | 10,563 | 6,629 | 3,682 | 1 |
| BatchRead100Complex | **4,911** | 6,536 | 11,661 | 7,727 | 4,779 | 1 |
| BatchUpdate100 | **237** | 372 | 653 | 408 | — | 1 |
| BatchDelete100 | **143** | 279 | 482 | 270 | — | 1 |

These results describe this environment and workload. Repeat the benchmarks on
your target system before drawing conclusions about other deployments.
