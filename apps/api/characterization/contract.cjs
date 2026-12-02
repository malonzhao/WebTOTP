"use strict";

const fs = require("fs");
const path = require("path");
const common = require("./common.cjs");

/** JSON 请求头。 */
const J = { "content-type": "application/json" };

/** 引用变量的 Bearer 鉴权头。 */
function A(variable) {
  return { authorization: `Bearer {{${variable}}}` };
}

/** 鉴权加 JSON 的请求头。 */
function AJ(variable) {
  return { ...A(variable), ...J };
}

/** 构造一条请求模板。 */
function ex(
  name,
  method,
  requestPath,
  { headers = {}, body, rawBody, capture = {}, wait = 0 } = {},
) {
  const request = { method, path: requestPath, headers };
  if (body !== undefined) request.body = body;
  if (rawBody !== undefined) request.rawBody = rawBody;
  return { name, waitBeforeMs: wait, request, capture };
}

/** 根据 golden.json 中的固定数据构造完整请求清单。 */
function buildExchanges(golden) {
  const T = (label) => golden.tokens.find((t) => t.label === label).token;
  const B = (username, platformName, accountName) =>
    golden.legacyBindings.find(
      (b) =>
        b.username === username &&
        b.platformName === platformName &&
        b.accountName === accountName,
    ).id;
  const P = (platformName) =>
    golden.legacyBindings.find((b) => b.platformName === platformName)
      .platformId;
  const adminOwn = [
    B("admin", "GitHub", "octocat"),
    B("admin", "Google", "git-user"),
    B("admin", "AWS", "GITHUB-UPPER"),
  ];
  const aliceSlack = B("alice", "Slack", "alice");
  const bobBinding = B("bob", "Google", "bob");
  const unknownId = "cunknown000000000000000000";
  const login = (username, password) => ({
    headers: J,
    body: { username, password },
  });
  const wrongLogin = (lang) => ({
    headers: { ...J, "accept-language": lang },
    body: { username: "admin", password: "wrong-password" },
  });
  const origin = (value) => (value ? { origin: value } : {});

  return [
    ex("login-admin", "POST", "/api/auth/login", {
      ...login("admin", "admin123"),
      capture: { adminAccess: "accessToken", adminRefresh: "refreshToken" },
    }),

    ex("unknown-path", "GET", "/api/nope"),
    ex("method-mismatch", "PUT", "/api/auth/login"),
    ex("unknown-subpath-protected-no-auth", "GET", "/api/user-platforms/x/y"),
    ex(
      "unknown-subpath-protected-with-auth",
      "GET",
      "/api/user-platforms/x/y",
      { headers: A("adminAccess") },
    ),
    ex("trailing-slash", "GET", "/api/platforms/", {
      headers: A("adminAccess"),
    }),
    ex("login-invalid-json", "POST", "/api/auth/login", {
      headers: J,
      rawBody: '{"username":',
    }),
    ex("login-json-scalar", "POST", "/api/auth/login", {
      headers: J,
      rawBody: '"str"',
    }),
    ex("login-json-array", "POST", "/api/auth/login", {
      headers: J,
      rawBody: "[]",
    }),
    ex("login-no-body", "POST", "/api/auth/login"),
    ex("login-text-plain", "POST", "/api/auth/login", {
      headers: { "content-type": "text/plain" },
      body: { username: "admin", password: "admin123" },
    }),
    ex("login-oversized-body", "POST", "/api/auth/login", {
      headers: J,
      body: { username: "admin", password: "x".repeat(110 * 1024) },
    }),
    ex("cors-preflight-allowed-origin", "OPTIONS", "/api/auth/login", {
      headers: {
        origin: "http://localhost:5173",
        "access-control-request-method": "POST",
        "access-control-request-headers": "content-type,authorization",
      },
    }),
    ex("cors-preflight-other-origin", "OPTIONS", "/api/auth/login", {
      headers: {
        origin: "https://evil.example",
        "access-control-request-method": "POST",
        "access-control-request-headers": "content-type,authorization",
      },
    }),
    ex("cors-preflight-protected-route", "OPTIONS", "/api/users/profile", {
      headers: {
        origin: "http://localhost:5173",
        "access-control-request-method": "GET",
        "access-control-request-headers": "authorization",
      },
    }),
    ex("cors-request-allowed-origin", "GET", "/api/users/profile", {
      headers: { ...A("adminAccess"), ...origin("http://localhost:5173") },
    }),
    ex("cors-request-other-origin", "GET", "/api/users/profile", {
      headers: { ...A("adminAccess"), ...origin("https://evil.example") },
    }),
    ex("cors-request-no-origin", "GET", "/api/users/profile", {
      headers: A("adminAccess"),
    }),

    ex("refresh-alice-golden-token", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: T("alice-refresh-far-future") },
      capture: { aliceRotatedRefresh: "refreshToken" },
    }),
    ex("refresh-carol-disabled", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: T("carol-refresh-far-future") },
    }),
    ex("login-alice", "POST", "/api/auth/login", {
      ...login("alice", "alice-pass-1"),
      capture: { aliceAccess: "accessToken", aliceRefresh: "refreshToken" },
    }),
    ex("login-bob-short-password", "POST", "/api/auth/login", {
      ...login("bob", "short1"),
      capture: { bobAccess: "accessToken" },
    }),
    ex(
      "login-wrong-password",
      "POST",
      "/api/auth/login",
      login("admin", "wrong-password"),
    ),
    ex(
      "login-unknown-user",
      "POST",
      "/api/auth/login",
      login("nobody", "whatever-pass"),
    ),
    ex(
      "login-disabled-user",
      "POST",
      "/api/auth/login",
      login("carol", "carol-pass-1"),
    ),
    ex("login-empty-strings", "POST", "/api/auth/login", login("", "")),
    ex(
      "login-lang-zh-cn-preferred",
      "POST",
      "/api/auth/login",
      wrongLogin("zh-CN,zh;q=0.9,en;q=0.8"),
    ),
    ex("login-lang-fr-fr", "POST", "/api/auth/login", wrongLogin("fr-FR")),
    ex("login-lang-en-us", "POST", "/api/auth/login", wrongLogin("en-US")),
    ex("login-lang-zh-tw", "POST", "/api/auth/login", wrongLogin("zh-TW")),
    ex("login-lang-zh", "POST", "/api/auth/login", wrongLogin("zh")),
    ex("login-lang-zh-hk", "POST", "/api/auth/login", wrongLogin("zh-HK")),
    ex(
      "login-lang-quality-order",
      "POST",
      "/api/auth/login",
      wrongLogin("en;q=0.5,zh-TW;q=0.9"),
    ),
    ex(
      "login-lang-en-gb-first",
      "POST",
      "/api/auth/login",
      wrongLogin("en-GB,zh-CN;q=0.5"),
    ),
    ex("login-missing-password", "POST", "/api/auth/login", {
      headers: J,
      body: { username: "admin" },
    }),
    ex("login-missing-username", "POST", "/api/auth/login", {
      headers: J,
      body: { password: "admin123" },
    }),
    ex("login-numeric-username", "POST", "/api/auth/login", {
      headers: J,
      body: { username: 123, password: "admin123" },
    }),
    ex("login-unknown-user-missing-password", "POST", "/api/auth/login", {
      headers: J,
      body: { username: "nobody" },
    }),
    ex("login-empty-object", "POST", "/api/auth/login", {
      headers: J,
      body: {},
    }),
    ex("login-null-password", "POST", "/api/auth/login", {
      headers: J,
      body: { username: "admin", password: null },
    }),

    ex("refresh-success", "POST", "/api/auth/refresh", {
      wait: 1100,
      headers: J,
      body: { refreshToken: "{{adminRefresh}}" },
      capture: {
        adminRotatedAccess: "accessToken",
        adminRotatedRefresh: "refreshToken",
      },
    }),
    ex("refresh-superseded-token", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: "{{adminRefresh}}" },
    }),
    ex("refresh-malformed-token", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: "not-a-jwt" },
    }),
    ex("refresh-missing-field", "POST", "/api/auth/refresh", {
      headers: J,
      body: {},
    }),
    ex("refresh-numeric-token", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: 12345 },
    }),
    ex("refresh-other-secret", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: T("admin-refresh-other-secret") },
    }),
    ex("refresh-expired", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: T("admin-refresh-expired") },
    }),
    ex("refresh-failure-zh-cn", "POST", "/api/auth/refresh", {
      headers: { ...J, "accept-language": "zh-CN" },
      body: { refreshToken: "not-a-jwt" },
    }),
    ex("refresh-access-token-instead", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: "{{adminAccess}}" },
    }),
    ex("refresh-no-body", "POST", "/api/auth/refresh"),
    ex("relogin-first", "POST", "/api/auth/login", {
      ...login("admin", "admin123"),
      capture: { reloginRefresh1: "refreshToken" },
    }),
    ex("relogin-second", "POST", "/api/auth/login", {
      ...login("admin", "admin123"),
      wait: 1100,
      capture: { reloginRefresh2: "refreshToken" },
    }),
    ex("refresh-after-relogin-first-token", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: "{{reloginRefresh1}}" },
    }),
    ex("logout-valid-token", "POST", "/api/auth/logout", {
      headers: J,
      body: { refreshToken: "{{reloginRefresh2}}" },
    }),
    ex("refresh-after-logout", "POST", "/api/auth/refresh", {
      headers: J,
      body: { refreshToken: "{{reloginRefresh2}}" },
    }),
    ex("logout-invalid-token", "POST", "/api/auth/logout", {
      headers: J,
      body: { refreshToken: "not-a-jwt" },
    }),
    ex("logout-missing-field", "POST", "/api/auth/logout", {
      headers: J,
      body: {},
    }),
    ex("logout-no-body", "POST", "/api/auth/logout"),

    ex("profile-no-auth", "GET", "/api/users/profile"),
    ex("profile-malformed-token", "GET", "/api/users/profile", {
      headers: { authorization: "Bearer not-a-jwt" },
    }),
    ex("profile-other-secret", "GET", "/api/users/profile", {
      headers: { authorization: `Bearer ${T("admin-access-other-secret")}` },
    }),
    ex("profile-expired-token", "GET", "/api/users/profile", {
      headers: { authorization: `Bearer ${T("admin-access-expired")}` },
    }),
    ex("profile-basic-scheme", "GET", "/api/users/profile", {
      headers: { authorization: "Basic YWRtaW46YWRtaW4xMjM=" },
    }),
    ex("profile-lowercase-bearer", "GET", "/api/users/profile", {
      headers: { authorization: "bearer {{adminAccess}}" },
    }),
    ex("profile-refresh-token-as-access", "GET", "/api/users/profile", {
      headers: A("adminRotatedRefresh"),
    }),
    ex("profile-alice-golden-token", "GET", "/api/users/profile", {
      headers: { authorization: `Bearer ${T("alice-access-far-future")}` },
    }),
    ex("profile-carol-golden-token", "GET", "/api/users/profile", {
      headers: { authorization: `Bearer ${T("carol-access-far-future")}` },
    }),
    ex("profile-success", "GET", "/api/users/profile", {
      headers: A("adminAccess"),
    }),

    ex("password-confirmation-mismatch", "PATCH", "/api/users/password", {
      headers: AJ("aliceAccess"),
      body: {
        currentPassword: "alice-pass-1",
        newPassword: "weakpassword",
        confirmPassword: "weakpassword2",
      },
    }),
    ex("password-wrong-current", "PATCH", "/api/users/password", {
      headers: AJ("aliceAccess"),
      body: {
        currentPassword: "wrong-pass",
        newPassword: "weakpassword",
        confirmPassword: "weakpassword",
      },
    }),
    ex("password-same-as-current", "PATCH", "/api/users/password", {
      headers: AJ("aliceAccess"),
      body: {
        currentPassword: "alice-pass-1",
        newPassword: "alice-pass-1",
        confirmPassword: "alice-pass-1",
      },
    }),
    ex("password-success-weak", "PATCH", "/api/users/password", {
      headers: AJ("aliceAccess"),
      body: {
        currentPassword: "alice-pass-1",
        newPassword: "weakpassword",
        confirmPassword: "weakpassword",
      },
    }),
    ex(
      "login-alice-new-password",
      "POST",
      "/api/auth/login",
      login("alice", "weakpassword"),
    ),
    ex(
      "login-alice-old-password",
      "POST",
      "/api/auth/login",
      login("alice", "alice-pass-1"),
    ),
    ex("password-empty-object", "PATCH", "/api/users/password", {
      headers: AJ("aliceAccess"),
      body: {},
    }),
    ex("password-numeric-current", "PATCH", "/api/users/password", {
      headers: AJ("aliceAccess"),
      body: {
        currentPassword: 12345,
        newPassword: "anotherpass",
        confirmPassword: "anotherpass",
      },
    }),
    ex("password-empty-strings", "PATCH", "/api/users/password", {
      headers: AJ("aliceAccess"),
      body: { currentPassword: "", newPassword: "", confirmPassword: "" },
    }),
    ex("password-no-auth", "PATCH", "/api/users/password", {
      headers: J,
      body: { currentPassword: "a", newPassword: "b", confirmPassword: "b" },
    }),

    ex("username-taken", "PATCH", "/api/users/username", {
      headers: AJ("adminAccess"),
      body: { username: "alice" },
    }),
    ex("username-same-as-current", "PATCH", "/api/users/username", {
      headers: AJ("adminAccess"),
      body: { username: "admin" },
    }),
    ex("username-success", "PATCH", "/api/users/username", {
      headers: AJ("adminAccess"),
      body: { username: "root_admin" },
    }),
    ex("profile-after-rename-old-token", "GET", "/api/users/profile", {
      headers: A("adminAccess"),
    }),
    ex(
      "login-renamed-user",
      "POST",
      "/api/auth/login",
      login("root_admin", "admin123"),
    ),
    ex(
      "login-old-username-after-rename",
      "POST",
      "/api/auth/login",
      login("admin", "admin123"),
    ),
    ex("username-missing-field", "PATCH", "/api/users/username", {
      headers: AJ("adminAccess"),
      body: {},
    }),
    ex("username-numeric", "PATCH", "/api/users/username", {
      headers: AJ("adminAccess"),
      body: { username: 123 },
    }),
    ex("username-empty-string", "PATCH", "/api/users/username", {
      headers: AJ("adminAccess"),
      body: { username: "" },
    }),
    ex("profile-after-empty-username", "GET", "/api/users/profile", {
      headers: A("adminAccess"),
    }),
    ex("username-restore", "PATCH", "/api/users/username", {
      headers: AJ("adminAccess"),
      body: { username: "admin" },
    }),
    ex(
      "login-admin-after-restore",
      "POST",
      "/api/auth/login",
      login("admin", "admin123"),
    ),

    ex("platforms-list-default", "GET", "/api/platforms", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-page-2", "GET", "/api/platforms?page=2&limit=10", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-page-99", "GET", "/api/platforms?page=99", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-page-abc", "GET", "/api/platforms?page=abc", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-limit-0", "GET", "/api/platforms?limit=0", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-page-negative", "GET", "/api/platforms?page=-1", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-page-fraction", "GET", "/api/platforms?page=1.5", {
      headers: A("adminAccess"),
    }),
    ex(
      "platforms-list-page-trailing-letters",
      "GET",
      "/api/platforms?page=2abc",
      { headers: A("adminAccess") },
    ),
    ex("platforms-list-page-empty", "GET", "/api/platforms?page=", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-limit-1000", "GET", "/api/platforms?limit=1000", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-page-0", "GET", "/api/platforms?page=0", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-limit-abc", "GET", "/api/platforms?limit=abc", {
      headers: A("adminAccess"),
    }),
    ex("platforms-list-as-alice", "GET", "/api/platforms?limit=100", {
      headers: A("aliceAccess"),
    }),
    ex("platforms-list-no-auth", "GET", "/api/platforms"),
    ex("platform-get-existing", "GET", `/api/platforms/${P("GitHub")}`, {
      headers: A("adminAccess"),
    }),
    ex("platform-get-unknown", "GET", `/api/platforms/${unknownId}`, {
      headers: A("adminAccess"),
    }),
    ex("platform-create-new", "POST", "/api/platforms", {
      headers: AJ("adminAccess"),
      body: { name: "Notion" },
      capture: { newPlatformId: "id" },
    }),
    ex("platform-create-duplicate", "POST", "/api/platforms", {
      headers: AJ("adminAccess"),
      body: { name: "GitHub" },
    }),
    ex("platform-create-missing-name", "POST", "/api/platforms", {
      headers: AJ("adminAccess"),
      body: {},
    }),
    ex("platform-create-numeric-name", "POST", "/api/platforms", {
      headers: AJ("adminAccess"),
      body: { name: 42 },
    }),
    ex("platform-create-empty-name", "POST", "/api/platforms", {
      headers: AJ("adminAccess"),
      body: { name: "" },
      capture: { emptyNamePlatformId: "id" },
    }),
    ex("platform-create-extra-field", "POST", "/api/platforms", {
      headers: AJ("adminAccess"),
      body: { name: "Zoom", extra: true },
    }),
    ex("platform-create-as-alice-visible-to-admin", "POST", "/api/platforms", {
      headers: AJ("aliceAccess"),
      body: { name: "Alice Platform" },
    }),
    ex("platforms-list-after-create", "GET", "/api/platforms?limit=100", {
      headers: A("adminAccess"),
    }),
    ex("platform-rename-success", "PUT", "/api/platforms/{{newPlatformId}}", {
      headers: AJ("adminAccess"),
      body: { name: "Notion Renamed" },
    }),
    ex(
      "platform-rename-to-existing",
      "PUT",
      "/api/platforms/{{newPlatformId}}",
      { headers: AJ("adminAccess"), body: { name: "GitHub" } },
    ),
    ex("platform-rename-unknown", "PUT", `/api/platforms/${unknownId}`, {
      headers: AJ("adminAccess"),
      body: { name: "Whatever" },
    }),
    ex(
      "platform-get-before-empty-update",
      "GET",
      "/api/platforms/{{newPlatformId}}",
      { headers: A("adminAccess") },
    ),
    ex(
      "platform-rename-empty-object",
      "PUT",
      "/api/platforms/{{newPlatformId}}",
      { wait: 1100, headers: AJ("adminAccess"), body: {} },
    ),
    ex(
      "platform-get-after-empty-update",
      "GET",
      "/api/platforms/{{newPlatformId}}",
      { headers: A("adminAccess") },
    ),
    ex("platform-rename-same-name", "PUT", "/api/platforms/{{newPlatformId}}", {
      headers: AJ("adminAccess"),
      body: { name: "Notion Renamed" },
    }),
    ex("platform-rename-numeric", "PUT", "/api/platforms/{{newPlatformId}}", {
      headers: AJ("adminAccess"),
      body: { name: 42 },
    }),
    ex("platform-rename-null", "PUT", "/api/platforms/{{newPlatformId}}", {
      headers: AJ("adminAccess"),
      body: { name: null },
    }),
    ex(
      "platform-rename-extra-field",
      "PUT",
      "/api/platforms/{{newPlatformId}}",
      {
        headers: AJ("adminAccess"),
        body: { name: "Notion Extra", extra: true },
      },
    ),
    ex(
      "platform-get-after-extra-field-rename",
      "GET",
      "/api/platforms/{{newPlatformId}}",
      { headers: A("adminAccess") },
    ),
    ex("platform-delete-unknown", "DELETE", `/api/platforms/${unknownId}`, {
      headers: A("adminAccess"),
    }),
    ex(
      "platform-delete-with-bindings",
      "DELETE",
      `/api/platforms/${P("Bitbucket")}`,
      { headers: A("adminAccess") },
    ),
    ex("platform-get-deleted", "GET", `/api/platforms/${P("Bitbucket")}`, {
      headers: A("adminAccess"),
    }),
    ex(
      "bindings-admin-after-platform-delete",
      "GET",
      "/api/user-platforms?limit=100",
      { headers: A("adminAccess") },
    ),
    ex(
      "bindings-alice-after-platform-delete",
      "GET",
      "/api/user-platforms?limit=100",
      { headers: A("aliceAccess") },
    ),

    ex("bindings-list-default", "GET", "/api/user-platforms", {
      headers: A("adminAccess"),
    }),
    ex("bindings-list-limit-2", "GET", "/api/user-platforms?limit=2", {
      headers: A("adminAccess"),
    }),
    ex(
      "bindings-list-page-2-limit-2",
      "GET",
      "/api/user-platforms?page=2&limit=2",
      { headers: A("adminAccess") },
    ),
    ex("bindings-list-beyond-end", "GET", "/api/user-platforms?page=99", {
      headers: A("adminAccess"),
    }),
    ex("bindings-search-git", "GET", "/api/user-platforms?search=git", {
      headers: A("adminAccess"),
    }),
    ex("bindings-search-git-upper", "GET", "/api/user-platforms?search=GIT", {
      headers: A("adminAccess"),
    }),
    ex(
      "bindings-search-percent-encoded",
      "GET",
      "/api/user-platforms?search=%25",
      { headers: A("adminAccess") },
    ),
    ex("bindings-search-percent-raw", "GET", "/api/user-platforms?search=%", {
      headers: A("adminAccess"),
    }),
    ex("bindings-search-underscore", "GET", "/api/user-platforms?search=_", {
      headers: A("adminAccess"),
    }),
    ex(
      "bindings-search-my-underscore-name",
      "GET",
      "/api/user-platforms?search=my_name",
      { headers: A("adminAccess") },
    ),
    ex(
      "bindings-search-my-percent-name",
      "GET",
      "/api/user-platforms?search=my%25name",
      { headers: A("adminAccess") },
    ),
    ex(
      "bindings-search-padded",
      "GET",
      "/api/user-platforms?search=%20%20git%20%20",
      { headers: A("adminAccess") },
    ),
    ex(
      "bindings-search-over-200-chars",
      "GET",
      `/api/user-platforms?search=${"plain".repeat(41)}`,
      { headers: A("adminAccess") },
    ),
    ex(
      "bindings-search-platform-name",
      "GET",
      "/api/user-platforms?search=50%25_off",
      { headers: A("adminAccess") },
    ),
    ex("bindings-list-page-abc", "GET", "/api/user-platforms?page=abc", {
      headers: A("adminAccess"),
    }),
    ex("bindings-list-limit-0", "GET", "/api/user-platforms?limit=0", {
      headers: A("adminAccess"),
    }),
    ex("bindings-list-limit-negative", "GET", "/api/user-platforms?limit=-1", {
      headers: A("adminAccess"),
    }),
    ex("bindings-list-page-fraction", "GET", "/api/user-platforms?page=1.5", {
      headers: A("adminAccess"),
    }),
    ex("bindings-list-page-0", "GET", "/api/user-platforms?page=0", {
      headers: A("adminAccess"),
    }),
    ex("bindings-list-page-negative", "GET", "/api/user-platforms?page=-1", {
      headers: A("adminAccess"),
    }),
    ex("bindings-list-limit-abc", "GET", "/api/user-platforms?limit=abc", {
      headers: A("adminAccess"),
    }),
    ex(
      "bindings-list-page-trailing-letters",
      "GET",
      "/api/user-platforms?page=2abc&limit=2",
      { headers: A("adminAccess") },
    ),
    ex("bindings-list-alice", "GET", "/api/user-platforms", {
      headers: A("aliceAccess"),
    }),
    ex("bindings-list-no-auth", "GET", "/api/user-platforms"),

    ex("binding-create-success", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: {
        platformId: P("GitHub"),
        accountName: "new-account",
        secret: "JBSWY3DPEHPK3PXP",
      },
      capture: { newBindingId: "id" },
    }),
    ex("binding-create-duplicate", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: {
        platformId: P("GitHub"),
        accountName: "new-account",
        secret: "JBSWY3DPEHPK3PXP",
      },
    }),
    ex("binding-create-same-as-other-user", "POST", "/api/user-platforms", {
      headers: AJ("aliceAccess"),
      body: {
        platformId: P("GitHub"),
        accountName: "new-account",
        secret: "JBSWY3DPEHPK3PXP",
      },
    }),
    ex("binding-create-unknown-platform", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: {
        platformId: unknownId,
        accountName: "unknown-platform",
        secret: "JBSWY3DPEHPK3PXP",
      },
    }),
    ex("binding-create-missing-platform-id", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: { accountName: "missing-platform", secret: "JBSWY3DPEHPK3PXP" },
    }),
    ex("binding-create-missing-account-name", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: { platformId: P("Google"), secret: "JBSWY3DPEHPK3PXP" },
    }),
    ex("binding-create-missing-secret", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: { platformId: P("GitHub"), accountName: "missing-secret" },
    }),
    ex("binding-create-numeric-secret", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: {
        platformId: P("GitHub"),
        accountName: "numeric-secret",
        secret: 123456,
      },
    }),
    ex("binding-create-empty-secret", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: {
        platformId: P("GitHub"),
        accountName: "empty-secret",
        secret: "",
      },
      capture: { emptySecretBindingId: "id" },
    }),
    ex("binding-create-empty-account-name", "POST", "/api/user-platforms", {
      headers: AJ("adminAccess"),
      body: {
        platformId: P("Google"),
        accountName: "",
        secret: "JBSWY3DPEHPK3PXP",
      },
    }),
    ex("binding-create-no-auth", "POST", "/api/user-platforms", {
      headers: J,
      body: {
        platformId: P("GitHub"),
        accountName: "x",
        secret: "JBSWY3DPEHPK3PXP",
      },
    }),
    ex(
      "binding-otp-empty-secret",
      "POST",
      "/api/user-platforms/{{emptySecretBindingId}}/otp",
      { headers: A("adminAccess") },
    ),
    ex("binding-delete-own", "DELETE", "/api/user-platforms/{{newBindingId}}", {
      headers: A("adminAccess"),
    }),
    ex("binding-delete-unknown", "DELETE", `/api/user-platforms/${unknownId}`, {
      headers: A("adminAccess"),
    }),
    ex(
      "binding-delete-other-user",
      "DELETE",
      `/api/user-platforms/${aliceSlack}`,
      { headers: A("adminAccess") },
    ),
    ex("binding-otp-own", "POST", `/api/user-platforms/${adminOwn[0]}/otp`, {
      headers: A("adminAccess"),
    }),
    ex("binding-otp-unknown", "POST", `/api/user-platforms/${unknownId}/otp`, {
      headers: A("adminAccess"),
    }),
    ex(
      "binding-otp-other-user",
      "POST",
      `/api/user-platforms/${aliceSlack}/otp`,
      { headers: A("adminAccess") },
    ),
    ex(
      "binding-otp-undecryptable",
      "POST",
      `/api/user-platforms/${bobBinding}/otp`,
      { headers: A("bobAccess") },
    ),
    ex("batch-own-three", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: adminOwn },
    }),
    ex("batch-with-unknown", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: [adminOwn[0], unknownId] },
    }),
    ex("batch-with-other-user", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: [adminOwn[0], aliceSlack] },
    }),
    ex("batch-undecryptable", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("bobAccess"),
      body: { ids: [bobBinding] },
    }),
    ex("batch-missing-ids", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { id: [adminOwn[0]] },
    }),
    ex("batch-empty-array", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: [] },
    }),
    ex("batch-201-ids", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: Array.from({ length: 201 }, (_, i) => `id-${i}`) },
    }),
    ex("batch-duplicate-ids", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: [adminOwn[0], adminOwn[0]] },
    }),
    ex("batch-non-string-item", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: [adminOwn[0], 123] },
    }),
    ex("batch-empty-string-item", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: [adminOwn[0], ""] },
    }),
    ex("batch-extra-field", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: [adminOwn[0]], extra: true },
    }),
    ex("batch-ids-not-array", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: { ids: adminOwn[0] },
    }),
    ex("batch-empty-object", "POST", "/api/user-platforms/otp/batch", {
      headers: AJ("adminAccess"),
      body: {},
    }),
    ex("batch-no-body", "POST", "/api/user-platforms/otp/batch", {
      headers: A("adminAccess"),
    }),
  ];
}

/** 把模板中的 {{name}} 替换为已捕获的变量值。 */
function expand(value, vars) {
  if (typeof value === "string") {
    return value.replace(/\{\{(\w+)\}\}/g, (_, name) => {
      if (!(name in vars)) throw new Error(`变量 ${name} 尚未捕获`);
      return vars[name];
    });
  }
  if (Array.isArray(value)) return value.map((v) => expand(v, vars));
  if (value && typeof value === "object")
    return Object.fromEntries(
      Object.entries(value).map(([k, v]) => [k, expand(v, vars)]),
    );
  return value;
}

/** 按点路径读取 JSON 中的值。 */
function pick(obj, dotted) {
  return dotted
    .split(".")
    .reduce((acc, key) => (acc == null ? undefined : acc[key]), obj);
}

/** 把原始响应文本解析为 JSON，失败或为空时返回 null。 */
function parseBody(raw) {
  if (!raw) return null;
  try {
    return JSON.parse(raw);
  } catch {
    return null;
  }
}

/** 在 legacy.db 副本上起真实服务并按清单顺序采集所有交互。 */
async function main() {
  const golden = common.readJson(common.GOLDEN_PATH);
  const exchanges = buildExchanges(golden);
  const names = new Set();
  for (const e of exchanges) {
    if (names.has(e.name)) throw new Error(`重复的 name: ${e.name}`);
    names.add(e.name);
  }
  const shaBefore = common.sha256File(common.LEGACY_DB_PATH);
  const dir = common.makeTempDir("webtotp-contract-");
  const copy = path.join(dir, "legacy.db");
  fs.copyFileSync(common.LEGACY_DB_PATH, copy);
  const server = await common.startServer(copy);
  const vars = {};
  const recorded = [];
  try {
    for (const e of exchanges) {
      if (e.waitBeforeMs) await common.sleep(e.waitBeforeMs);
      const req = expand(e.request, vars);
      const prefix = "/api";
      if (!req.path.startsWith(prefix))
        throw new Error(`路径必须以 /api 开头: ${req.path}`);
      let bodyText;
      if (req.body !== undefined) bodyText = JSON.stringify(req.body);
      if (req.rawBody !== undefined) bodyText = req.rawBody;
      const res = await common.httpRequest(server.port, {
        method: req.method,
        path: req.path.slice(prefix.length),
        headers: req.headers,
        bodyText,
      });
      const body = parseBody(res.rawBody);
      for (const [variable, dotted] of Object.entries(e.capture)) {
        const value = pick(body, dotted);
        if (typeof value !== "string")
          throw new Error(
            `${e.name} 无法从 ${dotted} 捕获 ${variable}: ${res.rawBody}`,
          );
        vars[variable] = value;
      }
      recorded.push({
        ...e,
        response: {
          status: res.status,
          headers: res.headers,
          body,
          rawBody: res.rawBody,
        },
      });
      console.log(`${String(res.status).padEnd(4)}${e.name}`);
    }
  } finally {
    await server.stop();
    fs.rmSync(dir, { recursive: true, force: true });
  }
  const contract = {
    meta: {
      recordedAt: new Date().toISOString(),
      node: process.version,
      note: [
        "Recorded from the NestJS backend (node dist/main.js, with helmet and CORS) running on a copy of testdata/legacy.db.",
        "Paths are written as clients see them, with the /api prefix; the Node backend has no prefix (nginx strips it), so the recorder removed /api before sending.",
        "Requests were sent in array order over a fresh connection each (Node http client, agent: false, so it adds 'Connection: close' and 'Host: 127.0.0.1:<port>').",
        "When a request has 'body', it was sent as JSON.stringify(body); 'rawBody' was sent verbatim; content-length was computed from the bytes sent and is not listed in request.headers. No body field means no body was sent.",
        "waitBeforeMs is the real delay before sending; replays should advance their clock by the same amount.",
        "Response headers are complete and lower-cased; values that vary per run include date, etag, content-length, and anything derived from tokens, ids, or timestamps.",
      ].join(" "),
      config: {
        ENCRYPTION_KEY: common.TEST_CONFIG.encryptionKey,
        JWT_SECRET: common.TEST_CONFIG.jwtSecret,
        JWT_REFRESH_SECRET: common.TEST_CONFIG.jwtRefreshSecret,
        JWT_EXPIRES_IN: null,
        FRONTEND_URL: null,
        NODE_ENV: null,
        DATABASE_URL: "file:<copy of testdata/legacy.db>",
      },
      variables:
        "{{name}} in request.path, request.headers, request.body, or request.rawBody refers to a value captured by an earlier exchange: capture maps a variable name to a dot path (e.g. accessToken, data.0.id) in that exchange's parsed response body. Ids and tokens that exist in legacy.db or golden.json are written as literals.",
    },
    exchanges: recorded,
  };
  common.writeJson(common.CONTRACT_PATH, contract);
  const shaAfter = common.sha256File(common.LEGACY_DB_PATH);
  console.log(`legacy.db sha256 采集前 ${shaBefore}`);
  console.log(`legacy.db sha256 采集后 ${shaAfter}`);
  if (shaBefore !== shaAfter) throw new Error("legacy.db 在采集过程中被修改");
  console.log(`contract.json 已写出：${recorded.length} 条交互`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
