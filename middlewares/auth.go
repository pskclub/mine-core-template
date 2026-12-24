// Package middlewares holds the middleware a route reaches for by name.
//
// A route says what it needs and reads as one line:
//
//	e.GET("/users", c.Pagination, middlewares.AuthRequire(e))
//
// The point is that nothing has to be threaded through to get here. Passing the
// guard down as a parameter — every NewXxxHTTP taking one, every caller
// supplying it — made the answer to "what protects this route" three files away
// from the route.
//
// # Why registration
//
// Verifying a token means reading two tables that belong to two modules:
// access_tokens is auth's, users is the user module's. If this package imported
// them it would close a cycle, because their routes sit behind this middleware.
//
// So it imports neither. cmd.Modules — the one place that knows every module —
// registers the finished guard on the App with app.RegisterAuth, and this
// package picks it up from there. The cost is that the lookup is wired at
// startup rather than named in the type system; the arrangement that would avoid
// that is the parameter this replaces.
//
// The guard belongs to the App rather than to a variable here because a process
// can have more than one: every test builds its own, against its own database. A
// global would authenticate one parallel test's requests against another's data.
//
// An App nobody registered a guard on is closed, not open: core logs it while the
// routes are being registered and every guarded route answers 500, AuthOptional
// included.
package middlewares

import (
	"github.com/labstack/echo/v5"

	core "github.com/pskclub/mine-core/v2"
)

// AuthRequire rejects a request that does not carry a valid token.
//
//	e.POST("/notes", c.Create, middlewares.AuthRequire(e))
//
// It is written on each route rather than applied to a group. A group is safer —
// a route added later is protected by default — but it also means the only way
// to know whether a route is protected is to scroll up. Written out, each line
// answers that by itself, and every module has a test that names every route and
// asserts an anonymous caller is refused.
func AuthRequire(e *core.Server) echo.MiddlewareFunc {
	return e.App().Auth().Middleware()
}

// AuthOptional resolves a token when one is present and lets the request through
// when it is not, for endpoints that show more to a signed-in caller.
// c.GetUser() is nil for an anonymous one.
func AuthOptional(e *core.Server) echo.MiddlewareFunc {
	return e.App().Auth().Optional()
}

// AuthRole is AuthRequire plus a check on the caller's role.
//
//	e.DELETE("/users/:id", c.Delete, middlewares.AuthRole(e, "admin"))
//
// The role is ContextUser.Segment, which auth's ResolveToken leaves empty until
// accounts have one: fill it there first, or this refuses everybody.
//
// Only "who is calling" and "in what role". Whether that caller may touch *this
// row* is a business rule and belongs in the module's service, where it can see
// the row.
func AuthRole(e *core.Server, roles ...string) echo.MiddlewareFunc {
	auth := e.App().Auth()
	// Both halves: RequireRole only reads the caller Middleware has resolved, so
	// on its own it answers 401 to everyone.
	authenticate, allow := auth.Middleware(), auth.RequireRole(roles...)

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return authenticate(allow(next))
	}
}
