package middlewares_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/pskclub/mine-core-template/middlewares"
	core "github.com/pskclub/mine-core/v2"
	"github.com/pskclub/mine-core/v2/coretest"
	"github.com/pskclub/mine-core/v2/errmsgs"
)

// guarded is a server with one route per guard, and callers named by role: the
// token "admin" is a caller whose role is admin. The real lookup is auth's and is
// tested there; what is under test here is what each guard does with its answer.
func guarded(t *testing.T, register bool) *coretest.Server {
	t.Helper()

	srv := coretest.NewServer(t)
	if register {
		srv.App().RegisterAuth("default", core.NewAuth(
			func(_ context.Context, token string) (*core.ContextUser, error) {
				if token == "unknown" {
					return nil, errmsgs.Unauthorized
				}
				return &core.ContextUser{ID: "u1", Segment: token}, nil
			}))
	}

	caller := func(c core.IHTTPContext) error {
		id := "anonymous"
		if user := c.GetUser(); user != nil {
			id = user.ID
		}
		return c.JSON(http.StatusOK, map[string]string{"caller": id})
	}
	srv.GET("/require", caller, middlewares.AuthRequire(srv.Server))
	srv.GET("/optional", caller, middlewares.AuthOptional(srv.Server))
	srv.GET("/role", caller, middlewares.AuthRole(srv.Server, "admin", "staff"))

	return srv
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func TestAuthRequire(t *testing.T) {
	srv := guarded(t, true)

	srv.Get("/require").RequireStatus(http.StatusUnauthorized)
	srv.Get("/require", bearer("unknown")).RequireStatus(http.StatusUnauthorized)
	assert.Equal(t, "u1", srv.Get("/require", bearer("member")).RequireStatus(http.StatusOK).Map()["caller"])
}

func TestAuthOptional(t *testing.T) {
	srv := guarded(t, true)

	assert.Equal(t, "anonymous", srv.Get("/optional").RequireStatus(http.StatusOK).Map()["caller"])
	assert.Equal(t, "u1", srv.Get("/optional", bearer("member")).RequireStatus(http.StatusOK).Map()["caller"])
}

// AuthRole stands alone on a route, so it has to do both halves: 401 for nobody,
// 403 for somebody in the wrong role.
func TestAuthRole(t *testing.T) {
	srv := guarded(t, true)

	srv.Get("/role").RequireStatus(http.StatusUnauthorized)
	srv.Get("/role", bearer("member")).RequireStatus(http.StatusForbidden)
	assert.Equal(t, "u1", srv.Get("/role", bearer("admin")).RequireStatus(http.StatusOK).Map()["caller"])
	srv.Get("/role", bearer("staff")).RequireStatus(http.StatusOK)
}

// A server nobody gave a guard must be closed, AuthOptional included: a missing
// guard is a wiring mistake, never an open door.
func TestGuards_notRegistered(t *testing.T) {
	srv := guarded(t, false)

	for _, path := range []string{"/require", "/optional", "/role"} {
		srv.Get(path).RequireStatus(http.StatusInternalServerError)
		srv.Get(path, bearer("admin")).RequireStatus(http.StatusInternalServerError)
	}
}
