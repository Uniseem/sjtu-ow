import { expect, test } from "vitest"
import { handle } from "../server"
import { safeNext } from "@sjtu-ow/shared/navigation"
import { ApiError } from "@sjtu-ow/api"
import { accountErrorDocument } from "./account-form"

const user = { id: 7, nickname: "成员", email: "member@example.com", admin: false, superuser: false, caps: [], email_verified: true, is_sjtu: true }
async function page(url: string, loggedIn = false, flowEmail?: string) {
  return handle({ method: "GET", url, headers: { get: () => null } }, {
    apiBase: "http://api.test",
    fetch: async input => {
      const path = new URL(String(input)).pathname
      return Response.json(path === "/api/auth/verify-email/state" || path === "/api/auth/reset-password/code-state"
        ? { active: Boolean(flowEmail), ...(flowEmail ? { email: flowEmail } : {}) }
        : { user: loggedIn ? user : null })
    },
  })
}
test("next allows local return addresses and rejects external, encoded and malformed targets", () => {
  expect(safeNext("/scrims/8/?role=support#signup")).toBe("/scrims/8/?role=support#signup")
  for (const target of ["https://evil.test/", "//evil.test/", "/\\evil.test/", "/%5cevil.test/", "/%2fevil.test/", "/%", "/\nevil.test/", "https:evil.test", null]) {
    expect(safeNext(target, "/me/")).toBe("/me/")
  }
})
test("account rate limits become the standalone scriptless 429 document", () => {
  const html = accountErrorDocument(new ApiError(429, "rate_limited", "太快"))
  expect(html).toContain("<title>操作太频繁 · SJTU-OW</title>")
  expect(html).toContain('<p class="code" aria-hidden="true">429</p>')
  expect(html).not.toContain("<script")
  expect(accountErrorDocument(new ApiError(422, "invalid", "错了"))).toBeNull()
})
test("authenticated account entrances return a safe next with an actual 302", async () => {
  for (const url of ["/accounts/login/", "/accounts/signup/"]) {
    const next = await page(url + "?next=%2Fscrims%2F8%2F", true)
    expect(next.status).toBe(302)
    expect(next.headers.location).toBe("/scrims/8/")
    const external = await page(url + "?next=https%3A%2F%2Fevil.test", true)
    expect(external.headers.location).toBe("/")
  }
})
test("unused login-code and password-set entrances redirect instead of painting placeholders", async () => {
  const code = await page("/accounts/login/code/confirm/")
  expect([code.status, code.headers.location]).toEqual([302, "/accounts/login/"])
  const signedInCode = await page("/accounts/login/code/confirm/", true)
  expect([signedInCode.status, signedInCode.headers.location]).toEqual([302, "/"])
  const password = await page("/accounts/password/set/", true)
  expect([password.status, password.headers.location]).toEqual([301, "/me/registrations/#account"])
})
test("protected account pages send visitors to login before painting a form", async () => {
  for (const url of ["/accounts/reauthenticate/", "/accounts/password/change/"]) {
    const result = await page(url)
    expect(result.status).toBe(302)
    expect(result.headers.location).toBe("/accounts/login/?next=" + encodeURIComponent(url))
  }
})
test("confirmation carries its email in SSR and missing context goes to login", async () => {
  const missing = await page("/accounts/confirm-email/")
  expect([missing.status, missing.headers.location]).toEqual([302, "/accounts/login/"])
  const result = await page("/accounts/confirm-email/?email=new%40example.com&next=%2Fme%2F", false, "new@example.com")
  expect(result.status).toBe(200)
  expect(result.body).toContain('href="mailto:new@example.com"')
  expect(result.body).toContain('autocomplete="one-time-code"')
  expect(result.body).toContain('name="action" value="resend"')
})
test("registration requires terms consent without separate overseas storage checkbox and affiliation has no default (359)", async () => {
  const result = await page("/accounts/signup/")
  expect(result.body).toContain('name="agreed_terms"')
  expect(result.body).not.toContain('name="agreed_cross_border"')
  expect(result.body).not.toContain("境外服务器")
  expect(result.body).not.toMatch(/type="radio"[^>]*checked/)
  expect(result.body).toContain('rel="noopener"')
})

test("reset code page matches the old single code form without an unsupported resend action", async () => {
  const result = await page("/accounts/password/reset/confirm/?email=member%40screens.test", false, "member@screens.test")
  expect(result.status).toBe(200)
  expect(result.body).toContain('href="mailto:member@screens.test"')
  expect(result.body).toContain('name="code"')
  expect(result.body).not.toContain('value="resend"')
  expect(result.body).not.toContain('重新发送验证码')
})

test("logout GET redirects guests safely and leaves a real confirmation for members", async () => {
  for (const [query, target] of [["", "/"], ["?next=%2Fnews%2F", "/news/"], ["?next=https%3A%2F%2Fevil.test", "/"]]) {
    const guest = await page("/accounts/logout/" + query)
    expect([guest.status, guest.headers.location]).toEqual([302, target])
  }
  const member = await page("/accounts/logout/", true)
  expect(member.status).toBe(200)
  expect(member.body).toContain("确定要退出当前账号吗？")
})

test("pending email explanation is visible help content, not an unknown component attribute", async () => {
  const result = await handle({ method: "GET", url: "/accounts/email/", headers: { get: () => null } }, {
    apiBase: "http://api.test",
    fetch: async (input) => Response.json(new URL(String(input)).pathname === "/api/session"
      ? { user }
      : { email: "member@example.com", pending_email: "pending@example.com", reauthenticated: true }),
  })
  expect(result.status).toBe(200)
  const plain = String(result.body).replace(/<!--.*?-->/g, "")
  expect(plain).toContain('<div class="c-field__help">新邮箱尚未验证。验证通过后才会替换。</div>')
  expect(plain).not.toContain('help="新邮箱')
})

test("verification renders only its anonymous API context and cannot be reopened by a query address", async () => {
  const ended = await page("/accounts/confirm-email/?email=attacker%40example.com")
  expect([ended.status, ended.headers.location]).toEqual([302, "/accounts/login/"])
  const live = await page("/accounts/confirm-email/?email=attacker%40example.com", false, "submitted@example.com")
  expect(live.status).toBe(200)
  expect(live.body).toContain('href="mailto:submitted@example.com"')
  expect(live.body).not.toContain('mailto:attacker@example.com')
})

test("social_login mode renders two-column WeChat/Google/GitHub + Email on both login and signup, and scopes password gates per user (357)", async () => {
  const socialSite = { url: "https://sjtu.example", description: "", default_share_image_id: null, social_login: true }
  const renderWithSession = (url: string, sessionUser: unknown) =>
    handle({ method: "GET", url, headers: { get: () => null } }, {
      apiBase: "http://api.test",
      fetch: async (input) => {
        const path = new URL(String(input)).pathname
        if (path === "/api/session") return Response.json({ site: socialSite, user: sessionUser })
        if (path === "/api/me/registrations") return Response.json({ individual_signups: [] })
        return Response.json({ active: false })
      },
    })

  const loginRes = await renderWithSession("/accounts/login/", null)
  expect(loginRes.status).toBe(200)
  expect(loginRes.body).toContain("c-auth--split")
  expect(loginRes.body).toContain('value="wechat"')
  expect(loginRes.body).toContain('value="google"')
  expect(loginRes.body).toContain('value="github"')
  expect(loginRes.body).toContain('action="/accounts/login/"')
  expect(loginRes.body).toContain('href="/accounts/signup/"')
  expect(loginRes.body).toContain('href="/accounts/password/reset/"')
  expect(loginRes.body.indexOf("c-auth__col--social")).toBeLessThan(loginRes.body.indexOf("c-auth__col--email"))

  const signupRes = await renderWithSession("/accounts/signup/", null)
  expect(signupRes.status).toBe(200)
  expect(signupRes.body).toContain("c-auth--split")
  expect(signupRes.body).toContain('value="wechat"')
  expect(signupRes.body).toContain('value="google"')
  expect(signupRes.body).toContain('value="github"')
  expect(signupRes.body).toContain('action="/accounts/signup/"')
  expect(signupRes.body).toContain('name="nickname"')
  expect(signupRes.body).toContain('name="agreed_terms"')
  expect(signupRes.body).not.toContain('name="agreed_cross_border"')
  expect(signupRes.body).not.toContain("境外服务器")
  expect(signupRes.body.indexOf("c-auth__col--social")).toBeLessThan(signupRes.body.indexOf("c-auth__col--email"))

  // Email+password user can still access password change & password reauth even when site.social_login is true
  const pwdChange = await renderWithSession("/accounts/password/change/", { ...user, social_only: false })
  expect(pwdChange.status).toBe(200)
  expect(pwdChange.body).toContain('action="/accounts/password/change/"')

  // OIDC-only user is redirected away from password change and uses social reauth
  const oidcChange = await renderWithSession("/accounts/password/change/", { ...user, social_only: true })
  expect([oidcChange.status, oidcChange.headers.location]).toEqual([302, "/me/registrations/#account"])
  const oidcReauth = await renderWithSession("/accounts/reauthenticate/", { ...user, social_only: true })
  expect(oidcReauth.status).toBe(200)
  expect(oidcReauth.body).toContain("重新确认第三方登录")
})
