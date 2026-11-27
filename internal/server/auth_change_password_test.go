package server

import (
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// ---- helpers for POST /api/auth/change-password（原版 UI 路径） ----

func passwordChangeNew(t *testing.T, app *App, cookie *http.Cookie, payload any, headers map[string]string) *coreResponse {
	t.Helper()
	merged := map[string]string{}
	for name, value := range headers {
		merged[name] = value
	}
	if cookie != nil {
		merged["Cookie"] = cookie.Name + "=" + cookie.Value
	}
	return coreDo(t, app.Handler(), http.MethodPost, "/api/auth/change-password", payload, merged)
}

func TestMustChangePasswordBlocksAPIUntilChanged(t *testing.T) {
	app := coreTestApp(t, Config{})
	_, cookie := coreRegister(t, app, "pending@example.com", "secret123")
	rawKey := passwordCreateAPIKey(t, app, cookie, "ci")
	if _, err := app.db.Exec(`UPDATE "User" SET mustChangePassword = 1 WHERE email = ?`, "pending@example.com"); err != nil {
		t.Fatalf("设置 mustChangePassword 失败: %v", err)
	}

	me := coreDo(t, app.Handler(), http.MethodGet, "/api/auth/me", nil, coreCookieHeader(cookie))
	if me.status != http.StatusOK {
		t.Fatalf("强制改密时仍应能读取当前用户: %d %v", me.status, me.body)
	}
	config := coreDo(t, app.Handler(), http.MethodGet, "/api/config", nil, coreCookieHeader(cookie))
	if config.status != http.StatusOK {
		t.Fatalf("强制改密时仍应能读取公开配置: %d %v", config.status, config.body)
	}

	images := coreDo(t, app.Handler(), http.MethodGet, "/api/images", nil, coreCookieHeader(cookie))
	if images.status != http.StatusForbidden || coreErrorCode(t, images) != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("强制改密时应拒绝图库接口: %d %v", images.status, images.body)
	}
	created := coreDo(t, app.Handler(), http.MethodPost, "/api/apikeys",
		map[string]string{"name": "later"}, coreCookieHeader(cookie))
	if created.status != http.StatusForbidden || coreErrorCode(t, created) != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("强制改密时应拒绝创建 API Key: %d %v", created.status, created.body)
	}
	byKey := coreDo(t, app.Handler(), http.MethodGet, "/api/images", nil,
		map[string]string{"Authorization": "Bearer " + rawKey})
	if byKey.status != http.StatusForbidden || coreErrorCode(t, byKey) != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("强制改密时应拒绝已有 API Key: %d %v", byKey.status, byKey.body)
	}

	changed := passwordChangeNew(t, app, cookie,
		map[string]string{"oldPassword": "secret123", "newPassword": "brand-new-secret"}, nil)
	if changed.status != http.StatusOK {
		t.Fatalf("改密应当成功: %d %v", changed.status, changed.body)
	}
	var fresh *http.Cookie
	for _, candidate := range changed.cookies {
		if candidate.Name == app.cfg.AuthCookieName && candidate.Value != "" && candidate.MaxAge >= 0 {
			fresh = candidate
		}
	}
	if fresh == nil {
		t.Fatalf("改密成功后必须重签 Cookie: %v", changed.cookies)
	}
	after := coreDo(t, app.Handler(), http.MethodGet, "/api/images", nil, coreCookieHeader(fresh))
	if after.status != http.StatusOK {
		t.Fatalf("改密后图库接口应恢复: %d %v", after.status, after.body)
	}
}

func TestChangePasswordKeepsCurrentSessionAndAPIKeys(t *testing.T) {
	app := coreTestApp(t, Config{})
	_, cookie := coreRegister(t, app, "keep@example.com", "secret123")
	otherSession := passwordLoginCookie(t, app, "keep@example.com", "secret123")
	rawKey := passwordCreateAPIKey(t, app, cookie, "ci")
	if _, err := app.db.Exec(`UPDATE "User" SET mustChangePassword = 1 WHERE email = ?`, "keep@example.com"); err != nil {
		t.Fatalf("设置 mustChangePassword 失败: %v", err)
	}

	response := passwordChangeNew(t, app, cookie,
		map[string]string{"oldPassword": "secret123", "newPassword": "brand-new-secret"}, nil)
	if response.status != http.StatusOK || response.body["ok"] != true {
		t.Fatalf("改密应当成功: %d %v", response.status, response.body)
	}

	// 成功响应必须下发新版本 Cookie（当前会话保持登录），而不是清除 Cookie。
	var freshCookie *string
	for _, candidate := range response.cookies {
		if candidate.Name != app.cfg.AuthCookieName {
			continue
		}
		if candidate.MaxAge < 0 || candidate.Value == "" {
			t.Fatalf("改密成功后不应清除当前 Cookie: %+v", candidate)
		}
		value := candidate.Value
		freshCookie = &value
	}
	if freshCookie == nil {
		t.Fatalf("改密成功后必须重签 Cookie: %v", response.cookies)
	}
	if *freshCookie == cookie.Value {
		t.Fatalf("重签的 Cookie 必须带新的 sessionVersion")
	}

	me := coreDo(t, app.Handler(), http.MethodGet, "/api/auth/me", nil,
		map[string]string{"Cookie": app.cfg.AuthCookieName + "=" + *freshCookie})
	if me.status != http.StatusOK {
		t.Fatalf("改密后当前会话必须继续可用: %d %v", me.status, me.body)
	}
	if user, _ := me.body["user"].(map[string]any); user["mustChangePassword"] != false {
		t.Fatalf("改密后 mustChangePassword 必须为 false: %v", me.body)
	}

	// 其他设备上的旧会话因 sessionVersion 递增而失效。
	if stale := coreDo(t, app.Handler(), http.MethodGet, "/api/auth/me", nil, coreCookieHeader(otherSession)); stale.status != http.StatusUnauthorized {
		t.Fatalf("同账号其他会话必须失效: %d %v", stale.status, stale.body)
	}
	if stale := coreDo(t, app.Handler(), http.MethodGet, "/api/auth/me", nil, coreCookieHeader(cookie)); stale.status != http.StatusUnauthorized {
		t.Fatalf("旧 Cookie 必须失效: %d %v", stale.status, stale.body)
	}

	// 原版语义：自助改密不撤销 API Key。
	if keyResp := coreDo(t, passwordKeyAuthHandler(app), http.MethodGet, "/api/images", nil,
		map[string]string{"Authorization": "Bearer " + rawKey}); keyResp.status != http.StatusOK {
		t.Fatalf("自助改密必须保留 API Key: %d %v", keyResp.status, keyResp.body)
	}

	state := passwordLoadState(t, app, "keep@example.com")
	if state.version != 1 {
		t.Fatalf("sessionVersion 必须恰好递增一次: %d", state.version)
	}
	if state.mustChangePwd != 0 {
		t.Fatalf("改密后必须清除 mustChangePassword: %d", state.mustChangePwd)
	}
	if state.activeKeys != 1 {
		t.Fatalf("改密后 API Key 必须保留: %d", state.activeKeys)
	}
	if err := bcrypt.CompareHashAndPassword([]byte(state.hash), []byte("brand-new-secret")); err != nil {
		t.Fatalf("数据库必须保存新密码哈希: %v", err)
	}

	// 新密码可登录，旧密码不可。
	passwordLoginCookie(t, app, "keep@example.com", "brand-new-secret")
	oldLogin := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/login",
		map[string]string{"email": "keep@example.com", "password": "secret123"}, nil)
	if oldLogin.status != http.StatusBadRequest || coreErrorCode(t, oldLogin) != "INVALID_CREDENTIALS" {
		t.Fatalf("旧密码必须失效: %d %v", oldLogin.status, oldLogin.body)
	}
}

func TestChangePasswordValidationAndNoSideEffects(t *testing.T) {
	app := coreTestApp(t, Config{})
	_, cookie := coreRegister(t, app, "validate@example.com", "secret123")
	before := passwordLoadState(t, app, "validate@example.com")

	cases := map[string]struct {
		payload   string
		status    int
		errorCode string
	}{
		"missing-old":   {`{"newPassword":"brand-new-secret"}`, http.StatusBadRequest, "INVALID_PASSWORD"},
		"null-old":      {`{"oldPassword":null,"newPassword":"brand-new-secret"}`, http.StatusBadRequest, "INVALID_PASSWORD"},
		"empty-old":     {`{"oldPassword":"","newPassword":"brand-new-secret"}`, http.StatusBadRequest, "INVALID_PASSWORD"},
		"missing-new":   {`{"oldPassword":"secret123"}`, http.StatusBadRequest, "INVALID_PASSWORD"},
		"null-new":      {`{"oldPassword":"secret123","newPassword":null}`, http.StatusBadRequest, "INVALID_PASSWORD"},
		"short-new":     {`{"oldPassword":"secret123","newPassword":"12345"}`, http.StatusBadRequest, "INVALID_PASSWORD"},
		"number-old":    {`{"oldPassword":123456,"newPassword":"brand-new-secret"}`, http.StatusBadRequest, "INVALID_BODY"},
		"non-object":    {`[]`, http.StatusBadRequest, "INVALID_BODY"},
		"wrong-old":     {`{"oldPassword":"not-the-password","newPassword":"brand-new-secret"}`, http.StatusBadRequest, "INVALID_CREDENTIALS"},
		"same-password": {`{"oldPassword":"secret123","newPassword":"secret123"}`, http.StatusBadRequest, "SAME_PASSWORD"},
		"too-long-old":  {`{"oldPassword":"` + strings.Repeat("x", maxPasswordBytes+1) + `","newPassword":"brand-new-secret"}`, http.StatusBadRequest, "INVALID_CREDENTIALS"},
		"too-long-new":  {`{"oldPassword":"secret123","newPassword":"` + strings.Repeat("x", maxPasswordBytes+1) + `"}`, http.StatusBadRequest, "INVALID_PASSWORD"},
	}
	for name, testCase := range cases {
		t.Run(name, func(t *testing.T) {
			passwordResetLimiters(app)
			response := passwordChangeNew(t, app, cookie, testCase.payload, nil)
			if response.status != testCase.status {
				t.Fatalf("%s: 期望 %d，实际 %d: %v", name, testCase.status, response.status, response.body)
			}
			if code := coreErrorCode(t, response); code != testCase.errorCode {
				t.Fatalf("%s: 期望错误码 %s，实际 %s", name, testCase.errorCode, code)
			}
			if len(response.cookies) != 0 {
				t.Fatalf("%s: 失败响应不得改写 Cookie: %v", name, response.cookies)
			}
			if after := passwordLoadState(t, app, "validate@example.com"); after != before {
				t.Fatalf("%s: 失败不得有副作用: before=%+v after=%+v", name, before, after)
			}
		})
	}
}

func TestChangePasswordRequiresCookieSession(t *testing.T) {
	app := coreTestApp(t, Config{})
	_, cookie := coreRegister(t, app, "session@example.com", "secret123")
	rawKey := passwordCreateAPIKey(t, app, cookie, "ci")

	body := map[string]string{"oldPassword": "secret123", "newPassword": "brand-new-secret"}

	bearer := passwordChangeNew(t, app, nil, body, map[string]string{"Authorization": "Bearer " + rawKey})
	if bearer.status != http.StatusUnauthorized {
		t.Fatalf("Bearer 不能改密: %d %v", bearer.status, bearer.body)
	}
	anonymous := passwordChangeNew(t, app, nil, body, nil)
	if anonymous.status != http.StatusUnauthorized {
		t.Fatalf("无 Cookie 必须 401: %d %v", anonymous.status, anonymous.body)
	}
	if state := passwordLoadState(t, app, "session@example.com"); state.version != 0 {
		t.Fatalf("被拒绝的请求不得改密: %+v", state)
	}
}

func TestChangePasswordConcurrentHasSingleWinner(t *testing.T) {
	app := coreTestApp(t, Config{})
	_, cookie := coreRegister(t, app, "newrace@example.com", "secret123")
	passwordCreateAPIKey(t, app, cookie, "ci")

	bodies := []string{
		`{"oldPassword":"secret123","newPassword":"first-new-secret"}`,
		`{"oldPassword":"secret123","newPassword":"second-new-secret"}`,
	}
	headers := coreCookieHeader(cookie)

	statuses := make([]int, len(bodies))
	bodiesOut := make([]map[string]any, len(bodies))
	var waitGroup sync.WaitGroup
	start := make(chan struct{})
	for index := range bodies {
		waitGroup.Add(1)
		go func(i int) {
			defer waitGroup.Done()
			<-start
			status, parsed := testPasswordDo(app.Handler(), "/api/auth/change-password", bodies[i], headers)
			statuses[i] = status
			bodiesOut[i] = parsed
		}(index)
	}
	close(start)
	waitGroup.Wait()

	winners := 0
	for index, status := range statuses {
		switch status {
		case http.StatusOK:
			winners++
		case http.StatusBadRequest, http.StatusConflict:
			// 输家要么 bcrypt 比较时发现密码已变（400），要么条件更新命中 0 行（409）。
		default:
			t.Fatalf("并发改密出现意外状态 %d: %v", status, bodiesOut[index])
		}
	}
	if winners != 1 {
		t.Fatalf("并发改密只能有一个赢家: %v %v", statuses, bodiesOut)
	}
	state := passwordLoadState(t, app, "newrace@example.com")
	if state.version != 1 {
		t.Fatalf("并发改密后 sessionVersion 应为 1: %d", state.version)
	}
	if state.activeKeys != 1 {
		t.Fatalf("新路径改密后 API Key 必须保留: %d", state.activeKeys)
	}
}

// TestMustChangePasswordKeepsRecoveryAndHeadExempt 固定门禁的明确豁免：
//   - GET 豁免同样适用于 HEAD（me/config/health）；
//   - 公开找回入口保留各自的输入校验、限流与令牌校验，不被门禁拦成 403；
//   - 图库与凭据管理仍被拦下。
func TestMustChangePasswordKeepsRecoveryAndHeadExempt(t *testing.T) {
	app := coreTestApp(t, Config{})
	_, cookie := coreRegister(t, app, "pending-exempt@example.com", "secret123")
	if _, err := app.db.Exec(`UPDATE "User" SET mustChangePassword = 1 WHERE email = ?`, "pending-exempt@example.com"); err != nil {
		t.Fatalf("设置 mustChangePassword 失败: %v", err)
	}
	auth := coreCookieHeader(cookie)

	for _, target := range []string{"/api/auth/me", "/api/config", "/api/health"} {
		head := coreDo(t, app.Handler(), http.MethodHead, target, nil, auth)
		if head.status != http.StatusOK {
			t.Fatalf("HEAD %s 应与 GET 同规则豁免: status=%d body=%v", target, head.status, head.body)
		}
	}

	// 找回密码：非法邮箱仍是 400 INVALID_EMAIL，未配置邮件仍是 503 MAIL_UNAVAILABLE。
	invalidEmail := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/forgot-password",
		map[string]string{"email": "not-an-email"}, auth)
	if invalidEmail.status != http.StatusBadRequest || coreErrorCode(t, invalidEmail) != "INVALID_EMAIL" {
		t.Fatalf("非法邮箱应仍是 400 INVALID_EMAIL: %d %v", invalidEmail.status, invalidEmail.body)
	}
	forgot := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/forgot-password",
		map[string]string{"email": "pending-exempt@example.com"}, auth)
	if forgot.status != http.StatusServiceUnavailable || coreErrorCode(t, forgot) != "MAIL_UNAVAILABLE" {
		t.Fatalf("未配置邮件时应保持 503 MAIL_UNAVAILABLE: %d %v", forgot.status, forgot.body)
	}

	// 重置密码：令牌与密码校验照旧，不是门禁 403。
	reset := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/reset-password",
		map[string]string{"token": "not-a-token", "password": "brand-new-secret"}, auth)
	if reset.status != http.StatusBadRequest || coreErrorCode(t, reset) != "INVALID_TOKEN" {
		t.Fatalf("非法令牌应仍是 400 INVALID_TOKEN: %d %v", reset.status, reset.body)
	}
	weak := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/reset-password",
		map[string]string{"token": "not-a-token", "password": "123"}, auth)
	if weak.status != http.StatusBadRequest || coreErrorCode(t, weak) != "INVALID_PASSWORD" {
		t.Fatalf("密码位数不足应仍是 400 INVALID_PASSWORD: %d %v", weak.status, weak.body)
	}

	images := coreDo(t, app.Handler(), http.MethodGet, "/api/images", nil, auth)
	if images.status != http.StatusForbidden || coreErrorCode(t, images) != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("图库接口仍应 403 PASSWORD_CHANGE_REQUIRED: %d %v", images.status, images.body)
	}
	keys := coreDo(t, app.Handler(), http.MethodGet, "/api/apikeys", nil, auth)
	if keys.status != http.StatusForbidden || coreErrorCode(t, keys) != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("API Key 管理仍应 403 PASSWORD_CHANGE_REQUIRED: %d %v", keys.status, keys.body)
	}

	// 带待改密 Cookie 也能用邮件令牌真正重置密码（不需要真实 SMTP）：成功路径照旧清标记。
	var userID int64
	if err := app.db.QueryRow(`SELECT id FROM "User" WHERE email = ?`, "pending-exempt@example.com").Scan(&userID); err != nil {
		t.Fatalf("读取账号 id 失败: %v", err)
	}
	rawToken := strings.Repeat("d", 64)
	coreInsertAccountToken(t, app, userID, accountTokenPurposePasswordReset, rawToken,
		"pending-exempt@example.com", "pending-exempt@example.com", 0,
		coreTimestamp(time.Now().Add(time.Minute)))
	resetOK := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/reset-password",
		map[string]string{"token": rawToken, "password": "brand-new-secret"}, auth)
	if resetOK.status != http.StatusOK {
		t.Fatalf("待改密会话应能用邮件令牌重置密码: %d %v", resetOK.status, resetOK.body)
	}
	var (
		mustChange int
		version    int64
	)
	if err := app.db.QueryRow(`SELECT mustChangePassword, sessionVersion FROM "User" WHERE id = ?`, userID).
		Scan(&mustChange, &version); err != nil {
		t.Fatalf("读取重置后的账号状态失败: %v", err)
	}
	if mustChange != 0 || version != 1 {
		t.Fatalf("重置后应清 mustChangePassword 且 sessionVersion=1: mustChange=%d version=%d", mustChange, version)
	}
}

// TestPasswordChangeGateKeepsPublicAuthEntries 固定公开认证入口的豁免边界：
// 登录与注册是公开入口，即使请求恰好带着待改密 Cookie，也继续按原有规则校验
// （状态码与错误码不变），门禁不得把它们改写成 403 PASSWORD_CHANGE_REQUIRED。
// 同时断言登录不会绕过门禁：新签发的 Cookie 仍然受待改密限制。
func TestPasswordChangeGateKeepsPublicAuthEntries(t *testing.T) {
	app := coreTestApp(t, Config{})
	_, cookie := coreRegister(t, app, "pending-public@example.com", "secret123")
	if _, err := app.db.Exec(`UPDATE "User" SET mustChangePassword = 1 WHERE email = ?`, "pending-public@example.com"); err != nil {
		t.Fatalf("设置 mustChangePassword 失败: %v", err)
	}
	auth := coreCookieHeader(cookie)

	// 登录成功：与不带 Cookie 时同样的 200 + 重签 Cookie。
	login := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/login",
		map[string]string{"email": "pending-public@example.com", "password": "secret123"}, auth)
	if login.status != http.StatusOK || login.body["ok"] != true {
		t.Fatalf("待改密 Cookie 不得阻止登录: %d %v", login.status, login.body)
	}
	var fresh *http.Cookie
	for _, candidate := range login.cookies {
		if candidate.Name == app.cfg.AuthCookieName && candidate.Value != "" {
			fresh = candidate
		}
	}
	if fresh == nil {
		t.Fatalf("登录成功必须签发 Cookie: %v", login.cookies)
	}
	// 登录只是重新签发同一会话版本，待改密状态没有解除。
	gate := coreDo(t, app.Handler(), http.MethodGet, "/api/images", nil, coreCookieHeader(fresh))
	if gate.status != http.StatusForbidden || coreErrorCode(t, gate) != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("登录后的新 Cookie 仍应受门禁限制: %d %v", gate.status, gate.body)
	}

	// 登录失败仍是原有错误码，不是门禁的 403。
	wrong := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/login",
		map[string]string{"email": "pending-public@example.com", "password": "wrong-password"}, auth)
	if wrong.status != http.StatusBadRequest || coreErrorCode(t, wrong) != "INVALID_CREDENTIALS" {
		t.Fatalf("错误密码必须仍是 400 INVALID_CREDENTIALS: %d %v", wrong.status, wrong.body)
	}

	// 注册：非法邮箱仍是 400 INVALID_EMAIL；已有账号且缺激活码仍是 400 ACTIVATION_CODE_REQUIRED。
	badEmail := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/register",
		map[string]string{"email": "not-an-email", "password": "secret123"}, auth)
	if badEmail.status != http.StatusBadRequest || coreErrorCode(t, badEmail) != "INVALID_EMAIL" {
		t.Fatalf("非法邮箱注册必须仍是 400 INVALID_EMAIL: %d %v", badEmail.status, badEmail.body)
	}
	noCode := coreDo(t, app.Handler(), http.MethodPost, "/api/auth/register",
		map[string]string{"email": "another@example.com", "password": "secret123"}, auth)
	if noCode.status != http.StatusBadRequest || coreErrorCode(t, noCode) != "ACTIVATION_CODE_REQUIRED" {
		t.Fatalf("缺少激活码必须仍是 400 ACTIVATION_CODE_REQUIRED: %d %v", noCode.status, noCode.body)
	}

	// 豁免只覆盖公开入口：同一 Cookie 的业务请求仍然是 403。
	again := coreDo(t, app.Handler(), http.MethodGet, "/api/images", nil, auth)
	if again.status != http.StatusForbidden || coreErrorCode(t, again) != "PASSWORD_CHANGE_REQUIRED" {
		t.Fatalf("业务接口仍应 403 PASSWORD_CHANGE_REQUIRED: %d %v", again.status, again.body)
	}
}
