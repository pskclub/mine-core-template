---
name: mine-core-database
description: Work with the database in this mine-core service — adding or changing a table (prisma migration + Go model + testkit registration), writing a module store on repository.Repo[M], scopes, pagination, transactions, soft vs hard delete, and the two GORM traps. Use whenever a schema, model, store or query changes.
---

# Schema, models and stores

## Adding or changing a table

**Nothing in Go migrates the database.** Prisma owns the schema; Go owns
everything else. The order matters:

1. Edit `prisma/schema/<module>.prisma` — **one file per module**, matching the
   Go layout ([notes.prisma](../../../prisma/schema/notes.prisma)).
2. `make migrate-dev` — authors a migration on the host against the postgres
   published on localhost (it prompts for a name and needs a shadow database).
3. Add the struct in [models/](../../../models/).
4. **Register it in `allModels()` in [testkit/testkit.go](../../../testkit/testkit.go)** —
   the sqlite suite builds its tables from that list. Forgetting this is a
   "no such table" that looks like a code bug.
5. `make generate` if `prisma/seed.ts` touches it.
6. `make migrate` applies committed migrations in a container — the same step CI runs.

**Do not declare prisma relations across module boundaries.** A relation invites
a join, and a join across two modules' tables is exactly the coupling this layout
prevents. Store `user_id` as a plain column and resolve names through the owning
module's service. Index for the real access pattern
(`@@index([user_id, created_at])`, not `user_id` alone).

## Models

`models/` is the shared kernel: structs and column tags, **no behaviour**, and it
imports nothing from this repository (arch enforces both).

```go
type Note struct {
    BaseModel
    UserID string `json:"user_id" gorm:"column:user_id"`
    Title  string `json:"title" gorm:"column:title"`
    Pinned bool   `json:"pinned" gorm:"column:pinned"`
}

func (Note) TableName() string { return "notes" }
```

`models.BaseModel` gives `ID`/`CreatedAt`/`UpdatedAt`/`DeletedAt` (soft delete);
`BaseModelHardDelete` omits `DeletedAt`. Construct with
`models.NewBaseModel()` — it fills a UUID and both timestamps.

No GORM associations to another module's table: `Preload` would let any package
holding the struct read rows it does not own.

## The store

One package per module, the **only** one that queries that module's tables:

```go
// modules/note/store/note.store.go
func Note(ctx core.IContext) *repository.Repo[models.Note] {
    return repository.New[models.Note](ctx)
}

// Scopes are how a rule that must never be forgotten is written once.
func OwnedBy(ownerID string) func(*gorm.DB) *gorm.DB {
    return func(db *gorm.DB) *gorm.DB { return db.Where("user_id = ?", ownerID) }
}

func Search(q string) func(*gorm.DB) *gorm.DB {
    return func(db *gorm.DB) *gorm.DB {
        q = strings.TrimSpace(q)
        if q == "" {
            return db                    // always safe to pass
        }
        // LOWER(...) LIKE, not ILIKE — `make test` runs on sqlite
        return db.Where("LOWER(title) LIKE ?", "%"+strings.ToLower(q)+"%")
    }
}
```

Stores are **silent by design** — the framework's GORM logger already reports
failures, slow statements, and every statement at `LOG_LEVEL=debug`. What a
query *meant* is logged one layer up, in the service.

A query helper that names no model goes in `repo/`, which does not exist until
something needs it: look in core first, that is where the last one went.
Repositories themselves never go there — a shared repo package is the shortcut through which every
module ends up querying every table.

## `repository.Repo[M]`

Chainable and copy-on-write, so a shared value is never mutated behind a caller.

```
read    FindOne FindAll Take Last Count Exists Pluck Scan Raw FindInBatches
write   Create CreateInBatches Save Update Updates UpdateColumn(s) Delete HardDelete Exec
        FindOneOrCreate FindOneOrInit
        Upsert UpsertInBatches CreateIfNotExists CreateIfNotExistsInBatches
count   Affected().Updates / .Delete / ...  -> (rows, IError)
shape   Where Or Not Select Omit Order Limit Offset Group Having Distinct Table
        Joins InnerJoins Preload Scopes Unscoped Clauses Attrs Assign
page    Pagination(opts) -> *core.Page[M]
escape  DB() *gorm.DB
```

For transactions use `core.DBTransaction`, not the repository's `Transaction` —
see [Transactions](#transactions).

Every terminal method returns `core.IError` already typed — a missing row is
`NotFound`, a driver failure is `DBError` — so the service wraps with
`s.ctx.NewError(err, err)` and keeps that status.

## The two traps

**1. `Updates` with a struct skips zero values.** `pinned` going `true` → `false`
is silently dropped and the row comes back still pinned. Any column that can
legitimately hold `false`, `0` or `""` must be written with a map:

```go
store.Note(s.ctx).Scopes(store.OwnedBy(ownerID)).Where("id = ?", id).
    Updates(map[string]any{"title": input.Title, "pinned": input.Pinned})
```

**2. `opts.DefaultOrder(...)`, not `.Order()`.** `Pagination` already
applies `opts.OrderBy`; adding `Order()` emits the clause twice.

```go
opts := pageOptions.DefaultOrder("pinned DESC", "created_at DESC")
page, err := store.Note(s.ctx).Scopes(store.OwnedBy(ownerID), store.Search(opts.Q)).Pagination(opts)
```

It works on a nil `*PageOptions` and never changes the one it was given.

## Writes that race

Three things that used to need raw GORM are on the repository. Reach for them
before `.DB()`, and before reading a row to decide whether to insert it:

```go
// insert, or update these columns when the key is already there
repo.Upsert(&row, repository.OnConflict("sku").Update("price", "updated_at"))

// first caller wins; created says whether it was this one
created, err := repo.CreateIfNotExists(&row)

// a missing row is not an error, so ask how many there were
n, err := store.Note(s.ctx).Scopes(store.OwnedBy(ownerID)).Where("id = ?", id).Affected().Delete()
```

`index, ok := repository.UniqueViolation(err)` names what refused, which is how a
duplicate becomes the error of the right field without matching on the driver's
text.

## Ownership

Thread it as an explicit first argument (`ownerID string`) and apply it as a
**scope on every statement** — including the write that follows a read, because a
filter present on only one of two statements is the shape most ownership bugs
take. Never fetch and compare afterwards. "Not yours" answers **404**.

## Soft vs hard delete

`Delete` sets `deleted_at` and every later query hides the row. `HardDelete`
removes it and implies `Unscoped`, so it also sweeps rows a soft delete already
hid — which is what a retention job wants
([auth.job.go](../../../modules/auth/service/auth.job.go)). Use `Unscoped()` to
read soft-deleted rows deliberately.

## Transactions

`core.DBTransaction` hands the closure a **context**, not a `*gorm.DB`. Whatever
reads `ctx.DB()` from that context joins the transaction: this module's stores,
and another module's service reached through its deps factory. So no `tx`
parameter and no `repository.NewWithDB`. The worked example is
[user.service.go](../../../modules/user/service/user.service.go) `CreateMany`.

```go
err := core.DBTransaction(s.ctx, func(ctx core.IContext) core.IError {
    if err := store.Note(ctx).Where("id = ?", id).Delete(); err != nil {
        return ctx.NewError(err, err)  // any IError rolls back and comes out unchanged
    }
    if _, err := s.users(ctx).Find(ownerID); err != nil { // another module, same transaction
        return err
    }
    core.AfterDBCommit(ctx, func(ctx core.IContext) { /* mail, push, publish */ })
    return nil                         // nil commits
})
if err != nil {
    return err                         // already an IError, do not wrap it again
}
```

The rules that matter:

- **Inside the closure use the closure's `ctx`, never `s.ctx`.** `store.Note(s.ctx)`
  inside it writes outside the transaction and commits even when the rest rolls
  back, with no error or log line. Name the parameter `ctx` so it shadows the
  outer one. A service built on `s.ctx` is outside too: open a new one on `ctx`
  (`NewNoteService(ctx)`, `s.users(ctx)`).
- **Return an `IError`, not a raw `error`.** It comes out with the same code and
  status. A raw error becomes a 500 `DATABASE_ERROR`. To refuse the caller, return
  the `emsgs` sentinel and you are done.
- **Nested calls join, they do not nest.** A service that wraps its own work in
  `DBTransaction` is safe to call on its own or from inside another one. If a
  joined call fails, the whole transaction is rollback-only, even when the outer
  closure swallows the error. Use `core.DBSavepoint` for a step that may fail
  while the rest goes on.
- **No side effects inside.** An HTTP call, mail, push or publish cannot be rolled
  back. Register it with `core.AfterDBCommit(ctx, ...)`, which runs only after the
  outermost commit.
- **Only the `default` connection** is in the transaction, so `ctx.DBS("other")`
  and Mongo are not. Do not use the closure's `ctx` from more than one goroutine,
  and do not keep it after the closure returns: every query through it fails.
- **Inside the closure the context is a plain `core.IContext`.**
  `ctx.(core.IHTTPContext)` fails there, so read whatever you need from the request
  before opening the transaction.

A module still never touches another module's table directly. A transaction
that includes another module's writes goes through that module's service, the
same way a read would ([auth.deps.go](../../../modules/auth/service/auth.deps.go)).
The factory takes a context, so the closure's `ctx` carries the transaction across.

`repo.Transaction(func(tx *gorm.DB) error)` still works and is not deprecated.
Do not write new code with it: another module cannot join it without a
`...Tx(tx)` twin of every method.

**Testing:** open the context with
`testkit.Context(t, coretest.WithoutDefaultTransaction())`. Otherwise GORM's own
per-statement transaction hides a missing `DBTransaction`. Check both outcomes:
everything is there after success, and nothing is left after a forced failure,
including the other module's rows. Savepoints and `OutsideDBTransaction` need
`make test-integration`, because sqlite swallows savepoint errors and gives each
`:memory:` connection a database of its own.

Long form: `$CORE/docs/database-context-transactions.md` (the table of common
problems at the end is worth reading first).

## Before pushing

`make test` runs sqlite in memory. **`make test-integration` runs the real prisma
schema on postgres** — sqlite has no partial indexes, no UUID type and no
`ILIKE`, so it cannot reject a schema postgres would. Run it after any schema
change; it needs nothing installed, because [cmd/testpg](../../../cmd/testpg/)
starts a real postgres 17 for the run and throws it away.

Long form: `$CORE/docs/repository*.md`, `database-pagination.md`,
`database-context-transactions.md`; worked examples: `$CORE/examples/recipes/`
`upsert`, `unique-violation`, `owned-by-me`, `stock-transaction`, `optimistic-lock`.
