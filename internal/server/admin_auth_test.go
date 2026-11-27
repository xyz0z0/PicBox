package server

// 管理端路由的共同鉴权边界：
//   - 未登录 → 401；
//   - 已登录普通用户 → 403 FORBIDDEN；
//   - Bearer API Key（即使是管理员的 Key）→ 401，管理员接口只接受 Cookie 会话；
//   - 管理员 mustChangePassword=true 时仍可访问管理端。其余接口由服务端拒绝，
//     直到调用 change-password 清掉标记。

import (
	"net/http"
	"testing"
)

type adminTestRoute struct {
	method string
	path   string
}

var adminTestRoutes = []adminTestRoute{
	{http.MethodGet, "/api/admin/stats"},
	{http.MethodGet, "/api/admin/users"},
	{http.MethodPost, "/api/admin/users"},
	{http.MethodPatch, "/api/admin/users/1"},
	{http.MethodGet, "/api/admin/activation-codes"},
	{http.MethodPost, "/api/admin/activation-codes"},
	{http.MethodPatch, "/api/admin/activation-codes/00000000-0000-0000-0000-000000000000"},
	{http.MethodGet, "/api/admin/images"},
	{http.MethodPatch, "/api/admin/images/00000000-0000-0000-0000-000000000000"},
	{http.MethodDelete, "/api/admin/images/00000000-0000-0000-0000-000000000000"},
	{http.MethodGet, "/api/admin/audit-logs"},
}

func TestAdminRoutesRequireAdminCookieSession(t *testing.T) {
	env := adminTestNewApp(t, Config{})
	adminCookie := env.registerAdmin(t, "root@example.com", "rootpass123")
	_, userCookie := env.addUser(t, "plain@example.com")
	adminID := int64(1)
	adminKey := env.addAPIKey(t, adminID)

	for _, route := range adminTestRoutes {
		route := route
		t.Run(route.method+" "+route.path+"/anonymous", func(t *testing.T) {
			recorder := env.do(t, route.method, route.path, nil, adminTestAuth{})
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("匿名访问应为 401，实际 %d: %s", recorder.Code, recorder.Body.String())
			}
			if code := adminTestErrorCode(t, recorder); code != "UNAUTHORIZED" {
				t.Fatalf("匿名错误码应为 UNAUTHORIZED，实际 %q", code)
			}
		})

		t.Run(route.method+" "+route.path+"/normal-user", func(t *testing.T) {
			recorder := env.do(t, route.method, route.path, nil, adminTestCookieAuth(userCookie))
			if recorder.Code != http.StatusForbidden {
				t.Fatalf("普通用户应为 403，实际 %d: %s", recorder.Code, recorder.Body.String())
			}
			if code := adminTestErrorCode(t, recorder); code != "FORBIDDEN" {
				t.Fatalf("普通用户错误码应为 FORBIDDEN，实际 %q", code)
			}
		})

		t.Run(route.method+" "+route.path+"/api-key", func(t *testing.T) {
			recorder := env.do(t, route.method, route.path, nil, adminTestAuth{bearer: adminKey})
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("API Key 访问管理端应为 401，实际 %d: %s", recorder.Code, recorder.Body.String())
			}
		})

		t.Run(route.method+" "+route.path+"/admin", func(t *testing.T) {
			recorder := env.do(t, route.method, route.path, nil, adminTestCookieAuth(adminCookie))
			// 参数/请求体非法的 4xx 也可以接受：这里只断言"不再是鉴权失败"。
			if recorder.Code == http.StatusUnauthorized || recorder.Code == http.StatusForbidden {
				t.Fatalf("管理员不应被鉴权拒绝: %d %s", recorder.Code, recorder.Body.String())
			}
		})
	}
}

func TestAdminRoutesAllowMustChangePasswordAdmin(t *testing.T) {
	env := adminTestNewApp(t, Config{})
	adminCookie := env.registerAdmin(t, "root@example.com", "rootpass123")
	if _, err := env.app.db.Exec(`UPDATE "User" SET mustChangePassword = 1 WHERE id = 1`); err != nil {
		t.Fatalf("设置 mustChangePassword 失败: %v", err)
	}

	recorder := env.do(t, http.MethodGet, "/api/admin/stats", nil, adminTestCookieAuth(adminCookie))
	if recorder.Code != http.StatusOK {
		t.Fatalf("强制改密的管理员访问 stats 应为 200，实际 %d: %s", recorder.Code, recorder.Body.String())
	}

	// 普通用户即使 mustChangePassword=true 也不是管理员，仍然 403。
	userID, userCookie := env.addUser(t, "plain@example.com")
	if _, err := env.app.db.Exec(`UPDATE "User" SET mustChangePassword = 1 WHERE id = ?`, userID); err != nil {
		t.Fatalf("设置普通用户 mustChangePassword 失败: %v", err)
	}
	recorder = env.do(t, http.MethodGet, "/api/admin/stats", nil, adminTestCookieAuth(userCookie))
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("非管理员应为 403，实际 %d", recorder.Code)
	}
}

func TestAdminUnknownPathStaysNotFound(t *testing.T) {
	env := adminTestNewApp(t, Config{})
	adminCookie := env.registerAdmin(t, "root@example.com", "rootpass123")
	for _, path := range []string{"/api/admin/unknown", "/api/admin/", "/api/admin/users/1/extra"} {
		recorder := env.do(t, http.MethodGet, path, nil, adminTestCookieAuth(adminCookie))
		if recorder.Code != http.StatusNotFound {
			t.Fatalf("%s 应返回 404，实际 %d: %s", path, recorder.Code, recorder.Body.String())
		}
	}
}

// TestAdminRoutesMountedByNew 锁定共享契约：core 在 app.go 的 New 中必须挂载
// registerAdminRoutes()。这里故意不调用注册函数，直接通过 New 得到的 Handler 访问，
// 证明部署后的单二进制确实对外提供管理端接口（而不是只靠测试手动注册）。
func TestAdminRoutesMountedByNew(t *testing.T) {
	app, err := New(Config{DataDir: t.TempDir()})
	if err != nil {
		t.Fatalf("New() 失败: %v", err)
	}
	t.Cleanup(func() {
		if err := app.Close(); err != nil {
			t.Errorf("Close() 失败: %v", err)
		}
	})
	env := &adminTestEnv{app: app, handler: app.Handler()}
	adminCookie := env.registerAdmin(t, "root@example.com", "rootpass123")

	for _, target := range []string{"/api/admin/stats", "/api/admin/users", "/api/admin/activation-codes", "/api/admin/images", "/api/admin/audit-logs"} {
		recorder := env.do(t, http.MethodGet, target, nil, adminTestCookieAuth(adminCookie))
		if recorder.Code != http.StatusOK {
			t.Fatalf("%s 应由 New 挂载的管理端路由直接可用，实际 %d: %s", target, recorder.Code, recorder.Body.String())
		}
	}
}

// TestPasswordChangeGateLeavesAdminContractUnchanged 固定管理端的错误码归属：
// /api/admin/* 整段交给原有管理守卫，待改密状态不得改写它——管理员照常可用、
// 普通 Cookie 仍是 403 FORBIDDEN、Bearer 仍是 401、未知路径与方法保持既有 404。
// 对比基线与待改密状态两次观测，避免把契约写死成测试自身的猜测。
func TestPasswordChangeGateLeavesAdminContractUnchanged(t *testing.T) {
	env := adminTestNewApp(t, Config{})
	adminCookie := env.registerAdmin(t, "root@example.com", "rootpass123")
	userID, userCookie := env.addUser(t, "plain@example.com")
	adminKey := env.addAPIKey(t, 1)
	userKey := env.addAPIKey(t, userID)

	type adminProbe struct {
		name   string
		method string
		path   string
		auth   adminTestAuth
	}
	probes := []adminProbe{
		{"admin-stats", http.MethodGet, "/api/admin/stats", adminTestCookieAuth(adminCookie)},
		{"admin-stats-bearer", http.MethodGet, "/api/admin/stats", adminTestAuth{bearer: adminKey}},
		{"user-stats", http.MethodGet, "/api/admin/stats", adminTestCookieAuth(userCookie)},
		{"user-stats-bearer", http.MethodGet, "/api/admin/stats", adminTestAuth{bearer: userKey}},
		{"unknown-path", http.MethodGet, "/api/admin/unknown", adminTestCookieAuth(adminCookie)},
		{"admin-root", http.MethodGet, "/api/admin/", adminTestCookieAuth(userCookie)},
		{"deep-unknown", http.MethodGet, "/api/admin/users/1/extra", adminTestCookieAuth(userCookie)},
		{"wrong-method", http.MethodPost, "/api/admin/stats", adminTestCookieAuth(adminCookie)},
	}

	type adminOutcome struct {
		status int
		code   string
	}
	observe := func(probe adminProbe) adminOutcome {
		t.Helper()
		recorder := env.do(t, probe.method, probe.path, nil, probe.auth)
		outcome := adminOutcome{status: recorder.Code}
		body := adminTestJSON(t, recorder)
		if errorBody, ok := body["error"].(map[string]any); ok {
			outcome.code, _ = errorBody["code"].(string)
		}
		return outcome
	}

	baseline := make(map[string]adminOutcome, len(probes))
	for _, probe := range probes {
		baseline[probe.name] = observe(probe)
	}

	// 管理员与普通用户同时进入待改密状态：管理端的状态码与错误码必须逐条不变。
	for _, email := range []string{"root@example.com", "plain@example.com"} {
		if _, err := env.app.db.Exec(`UPDATE "User" SET mustChangePassword = 1 WHERE email = ?`, email); err != nil {
			t.Fatalf("设置 mustChangePassword 失败: %v", err)
		}
	}
	for _, probe := range probes {
		if got := observe(probe); got != baseline[probe.name] {
			t.Fatalf("%s（%s %s）在待改密状态下契约被改写：baseline=%+v got=%+v",
				probe.name, probe.method, probe.path, baseline[probe.name], got)
		}
	}

	// 逐条点名关键契约，避免基线本身恰好错在同一个方向。
	if got := observe(probes[0]); got.status != http.StatusOK {
		t.Fatalf("强制改密的管理员访问 stats 应为 200，实际 %+v", got)
	}
	if got := observe(probes[2]); got.status != http.StatusForbidden || got.code != "FORBIDDEN" {
		t.Fatalf("待改密普通用户访问管理端应为 403 FORBIDDEN，实际 %+v", got)
	}
	if got := observe(probes[1]); got.status != http.StatusUnauthorized || got.code != "UNAUTHORIZED" {
		t.Fatalf("待改密管理员的 API Key 访问管理端应为 401 UNAUTHORIZED，实际 %+v", got)
	}
	if got := observe(probes[3]); got.status != http.StatusUnauthorized || got.code != "UNAUTHORIZED" {
		t.Fatalf("待改密普通用户的 API Key 访问管理端应为 401 UNAUTHORIZED，实际 %+v", got)
	}
	for _, probe := range probes[4:] {
		if got := observe(probe); got.status != http.StatusNotFound || got.code != "NOT_FOUND" {
			t.Fatalf("%s 应保持 404 NOT_FOUND，实际 %+v", probe.name, got)
		}
	}
}
