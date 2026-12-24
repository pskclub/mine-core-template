---
name: mine-core-docs
description: Look up mine-core v2 framework API, behaviour, documentation or a worked example. Use before writing a kind of code this repository has none of yet (upload, webhook, SSE, queue, CSV, OTP, API key, upsert, ...), when you need the real signature, option, or semantics of anything under github.com/pskclub/mine-core/v2 (core.*, valid.*, repository.*, coretest.*, utils.*, errmsgs.*, mongorepo.*), when a compile error mentions mine-core, when upgrading the mine-core version, or before guessing how a framework helper behaves.
---

# Reading mine-core itself

**Never guess a signature — read it.** What a model remembers is Echo, Gin or
mine-core v1, and none of the three compiles here.

## Which copy

The module cache holds the docs, the recipes and the source **of the version this
service builds with**, offline. Prefer it:

```bash
CORE=$(go list -m -f '{{.Dir}}' github.com/pskclub/mine-core/v2)
```

Files under `$CORE` are read-only — never edit them. Without a shell, the same
pages are at `https://pskclub.github.io/mine-core`, for the **latest** release: a name
found there and refused by the compiler is newer than [go.mod](../../../go.mod).

## Where to look, in this order

| Need | In `$CORE` | On the site |
|---|---|---|
| the rules, tested snippets, mistakes agents make | not in the module | `/ai/AGENTS.md` |
| a whole task already solved, with its tests | `examples/recipes/` | `/v2/recipes/index.md` |
| the everyday calls on one page | `docs/cheatsheet.md` | `/v2/cheatsheet.md` |
| one subject in depth | `docs/<subject>.md` | `/v2/<subject>.md` |
| an exact signature | `go doc` (below) | `/v2/api/index.md` |
| what an error code means | `grep -rn "THE_CODE" "$CORE"` | `/v2/error-codes.md` |
| a symptom | `docs/troubleshooting.md` | `/v2/troubleshooting.md` |
| every page there is | `ls "$CORE/docs"` | `/llms.txt` |

Every page of the site is plain Markdown when its address ends in `.md`. The prose
is Thai; code and API names are English.

**Look in the recipes before designing something this repository has no example
of.** `ls "$CORE/examples/recipes"` names them by task: `idempotent-create`,
`webhook-receiver`, `direct-upload`, `one-time-code`, `api-keys`, `upsert`,
`walk-large-table`, `publish-after-commit`, `live-updates-sse`, ...

## This repository wins

The framework's rules are for any service; this one has already decided more. Take
the *technique* from a recipe and the *shape* from here:

| A recipe or the site's `AGENTS.md` shows | Here |
|---|---|
| a guard passed to `Routes(e, auth)`, or a group | `middlewares.AuthRequire(e)` on each route |
| JWT | opaque tokens in the database (`mine-core-auth`) |
| one package, `repository.New[M](ctx)` anywhere | handler → service → store, one module per feature |
| the request struct handed to the service | `utils.Copy` into a payload from `service/<name>.dto.go` |
| errors declared beside the code | `emsgs/<module>.emsgs.go` |
| `coretest.NewServer(t)` with routes by hand | `testkit.Serve(t)`, the service as it ships |
| AutoMigrate, or a hand-written table | prisma, then `allModels()` |

The site's `AGENTS.md` says the same thing itself: a service's own files win over
it. Do not copy it into this repository — it would go stale the next time go.mod moves.

## Before writing a helper

Check that core does not have it. These were written by hand in service after
service until they moved into the framework:

| Instead of | Use | Since |
|---|---|---|
| a `sync.Map` keyed by `*core.App` | `core.Provide` / `core.Resolve`, `app.RegisterAuth` / `app.Auth(name)` | v2.5 |
| `DefaultOrder(opts, ...)` of your own | `opts.DefaultOrder(...)` | v2.5 |
| `clause.OnConflict`, or read-then-insert | `repo.Upsert`, `repo.CreateIfNotExists` | v2.5 |
| `.DB()` to reach `RowsAffected` | `repo.Affected().Updates(...)` | v2.5 |
| matching the driver's text for a duplicate | `repository.UniqueViolation(err)` | v2.5 |
| a retry loop | `core.Retry` | v2.3 |
| a rate limiter, security headers | `core.RateLimit`, `core.SecureHeaders` | v2.3 |

## When the docs are not enough

The source is the authority, and the compiler over any page:

```bash
go doc github.com/pskclub/mine-core/v2.IHTTPContext
go doc github.com/pskclub/mine-core/v2/repository.Repo
grep -n "^type I[A-Za-z]* interface" "$CORE"/*.go        # every interface
grep -h "^func " "$CORE/valid"/*.go                       # every validation rule
```

`*_test.go` next to each file is the best behavioural spec — `cache_test.go`,
`job_runner_test.go`, `http_routing_test.go` show the intended usage.

## Upgrading the version

Read the changelog from the version in go.mod to the new one **first**:
`https://pskclub.github.io/mine-core/v2/changelog`, where a release that needs work says
so under **ต้องแก้ก่อนอัป** (change before upgrading) and **พฤติกรรมที่เปลี่ยน**
(behaves differently, still compiles). Then:

```bash
go get github.com/pskclub/mine-core/v2@vX.Y.Z
go mod tidy
make test && make test-integration && make lint
make api-check          # postmangen comes from the module, so the bump moves it too
```

A new release can also make something here redundant. Look for it in the table
above, and remove the local copy in the same change.
