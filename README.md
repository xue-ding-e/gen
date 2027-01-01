# GORM Gen

Friendly & Safer GORM powered by Code Generation.

[![Release](https://img.shields.io/github/v/release/go-gorm/gen)](https://github.com/go-gorm/gen/releases)
[![Go Report Card](https://goreportcard.com/badge/github.com/go-gorm/gen)](https://goreportcard.com/report/github.com/go-gorm/gen)
[![MIT license](https://img.shields.io/badge/license-MIT-brightgreen.svg)](https://opensource.org/licenses/MIT)
[![OpenIssue](https://img.shields.io/github/issues/go-gorm/gen)](https://github.com/go-gorm/gen/issues?q=is%3Aopen+is%3Aissue)
[![ClosedIssue](https://img.shields.io/github/issues-closed/go-gorm/gen)](https://github.com/go-gorm/gen/issues?q=is%3Aissue+is%3Aclosed)
[![TODOs](https://badgen.net/https/api.tickgit.com/badgen/github.com/go-gorm/gen)](https://www.tickgit.com/browse?repo=github.com/go-gorm/gen)
[![Go.Dev reference](https://img.shields.io/badge/go.dev-reference-blue?logo=go&logoColor=white)](https://pkg.go.dev/gorm.io/gen?tab=doc)

## Using this fork

The maintained branch of [xue-ding-e/gen](https://github.com/xue-ding-e/gen/tree/main)
is `main`. Keep `gorm.io/gen` in imports. Resolve a version once in the
application module and commit its `go.mod` and `go.sum`.

```sh
version=$(go list -m -f '{{.Version}}' github.com/xue-ding-e/gen@main) &&
go mod edit "-replace=gorm.io/gen=github.com/xue-ding-e/gen@$version" &&
go mod download gorm.io/gen
go list -m -json gorm.io/gen
```

Regenerate the DAO with this version to enable the typed model factory.
Use the same dependency selection for both the generator and the application.
This fork also provides read-only projections and per-update model isolation.
[Typed row scanning](https://github.com/xue-ding-e/gorm-gen-typedscan)
is an optional plugin. A new query predicate does not require a new binding.
The badges and general guides below refer to upstream GORM Gen.

## Overview

- Generate idiomatic, reusable DAO APIs from database schema and/or interface-based SQL templates
- Type-safe query DSL (fields, conditions, assignments) with strong static typing (including generics mode)
- Database-to-struct follows GORM conventions (tags, nullable/default/unsigned/index/type, etc.)
- Built on top of GORM: use the same plugins, dialectors, and ecosystem you already have

## Documentation

- Gen Guides (official site): https://gorm.io/gen/index.html
- GORM Guides: https://gorm.io/docs

## Quick Start

Install as a library:

```bash
go get gorm.io/gen@latest
```

### 1) Generate code

Create a generator entry (recommended: `cmd/gen/main.go`):

```go
package main

import (
	"gorm.io/driver/mysql"
	"gorm.io/gen"
	"gorm.io/gorm"
)

func main() {
	db, err := gorm.Open(mysql.Open("dsn"), &gorm.Config{})
	if err != nil {
		panic(err)
	}

	g := gen.NewGenerator(gen.Config{
		OutPath: "internal/dal/query",
		Mode:    gen.WithDefaultQuery | gen.WithQueryInterface, // enable query.SetDefault(db)
	})

	g.UseDB(db)
	g.ApplyBasic(g.GenerateAllTable()...)
	g.Execute()
}
```

Run generation:

```bash
go run ./cmd/gen
```

### 2) Use generated code

If you enabled `WithDefaultQuery`, initialize once at startup:

```go
package main

import (
	"context"

	"gorm.io/driver/mysql"
	"gorm.io/gorm"

	"your/module/internal/dal/query"
)

func main() {
	db, err := gorm.Open(mysql.Open("dsn"), &gorm.Config{})
	if err != nil {
		panic(err)
	}

	query.SetDefault(db)

	u := query.User
	_, _ = u.WithContext(context.Background()).
		Where(u.Age.Gt(18)).
		Find()
}
```

`query.SetDefault(db)` only needs to run once (e.g. during service startup). After that, use `query.<Table>` directly.

If you don’t want a global default, skip `WithDefaultQuery` and use:

```go
q := query.Use(db)
_, _ = q.User.WithContext(ctx).Where(q.User.Age.Gt(18)).Find()
```

More runnable examples: [examples](./examples)

### Reusable read-only projections in this fork

The `perf/gen-read-integration` branch adds `gen.NewReadQuery`. Pass a generated
DAO or a projection that belongs to one database. Prepare the root once,
then supply the context and parameters for each call. Use a private,
unmodified source query. This example uses the model and query packages
from [the runtime tests](./tests/runtime/read_query_test.go).

```go
func makePage(db *gorm.DB) func(context.Context, uint) ([]*model.User, error) {
    q := query.Use(db)
    u := q.User
    view := gen.NewReadQuery[model.User](u.WithContext(context.Background()).
        Select(u.ID, u.Name).Order(u.ID.Asc()).Limit(2), nil)
    return func(ctx context.Context, cursor uint) ([]*model.User, error) {
        return view.WithContext(ctx).Where(u.ID.Gt(cursor)).Find()
    }
}
```

A root and its context-bound starting points can serve independent reads.
Keep a chain with request-specific conditions local to its operation.
The view executes a query on every call. It holds no results. The
destination type must match the selected columns.

The second argument is a primary routing function, used only by
`OnPrimary()`. A missing route returns a query error when requested.
To read in a transaction, create a view from a DAO bound to the current
`tx`. The view stays on that transaction even when asked for the primary.
Rebuild the view when the database handle changes.

For a generated accessor that returns the same table repeatedly, prepare
the routing policy once with `router := gen.NewReadRouter(routeToPrimary)`.
Use `gen.ReadQueryWithRouter[model.User](source, router)` in the accessor.
Repeated access to the same source and router returns equal roots without
allocating another routing policy. The router should choose a connection
from its argument and must not capture a transaction or a request.

### Update models in this fork

An update can assign keys, timestamps and other values to GORM's statement
model before the database reports how many rows matched. This fork isolates
the registered template for each update. A key assigned to that template
before execution still participates in the update. Later writes do not
inherit keys from an earlier map, including a map that matched zero rows.

Use the typed struct passed to `Updates` or an explicit `Returning`
destination to receive changes. Do not rely on map updates writing into the
object originally supplied to `UseModel`. The template copy is shallow.
Keep reference-valued fields, write destinations, hooks and transaction
handles local to their operation. Always check errors and affected row counts.

## Common Setups

Gen has one generator entry point (`gen.NewGenerator(gen.Config{...})`). The main knobs you typically use are:

- What to generate: DB schema → models/query; plus optional interface-SQL methods
- How the query API looks: `Config.Mode` flags (`WithDefaultQuery`, `WithoutContext`, `WithQueryInterface`, `WithGeneric`)
- Code style: `Config.UseAny` emits `any` instead of `interface{}` in generated code (opt-in; target module needs Go 1.18+; also rewrites the literal text `interface{}` in comments and string literals)

### Setup A: DB schema → model + query (recommended baseline)

```go
g := gen.NewGenerator(gen.Config{
	OutPath: "internal/dal/query",
	Mode:    gen.WithDefaultQuery | gen.WithQueryInterface,

	FieldNullable:     true,
	FieldCoverable:    true,
	FieldWithIndexTag: true,
})
g.UseDB(db)
g.ApplyBasic(g.GenerateAllTable()...)
g.Execute()
```

### Generate from Go models

If your project already defines its models, pass them to Gen directly. GORM
resolves table names from the models and naming strategy.

```go
g := gen.NewGenerator(gen.Config{OutPath: "internal/dal/query"})
g.ApplyBasic(model.User{}, model.Order{})
g.Execute()
```

### Setup B: Interface SQL templates → reusable typed methods

Define an interface with SQL comments/templates:

```go
package dal

import "gorm.io/gen"

type UserMethods interface {
	// FindByID
	//
	// SELECT * FROM @@table WHERE id=@id
	FindByID(id int) gen.T

	// FindByOptionalName
	//
	// SELECT * FROM @@table
	// {{where}}
	// {{if name != ""}}
	// name=@name
	// {{end}}
	// {{end}}
	FindByOptionalName(name string) []gen.T
}
```

Bind the interface to a model in your project's model package.

```go
g.ApplyInterface(func(m UserMethods) {}, model.User{})
```

Template syntax reference exists in the test corpus: [method.go](./tests/diy_method/method.go).

### Setup C: Generics query API

Generics is not a separate “workflow”; it changes the generated query API surface for stronger typing.

```go
g := gen.NewGenerator(gen.Config{
	OutPath: "internal/dal/query",
	Mode:    gen.WithDefaultQuery | gen.WithGeneric,
})
```

## Recommended Project Layout

Keep code generation isolated and reproducible (works well with `go:generate` and CI).

```
your-repo/
  internal/
    dal/
      model/        # generated model structs (optional)
      query/        # generated query (+ DIY methods)
  cmd/
    gen/
      main.go       # generator entry (checked in)
```

## CLI Tool

If you prefer a CLI workflow, use GenTool:

- [GenTool README](./tools/gentool/README.md)
- [GenTool README (ZH-CN)](./tools/gentool/README.ZH_CN.md)

## Maintainers

[@riverchu](https://github.com/riverchu) [@iDer](https://github.com/idersec) [@qqxhb](https://github.com/qqxhb) [@dino-ma](https://github.com/dino-ma)

[@jinzhu](https://github.com/jinzhu)

## Contributing

[You can help to deliver a better GORM/Gen, check out things you can do](https://gorm.io/contribute.html)

## License

Released under the [MIT License](https://github.com/go-gorm/gen/blob/master/License)
