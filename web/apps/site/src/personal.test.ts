import { expect, test } from "vitest"
import { handle } from "../server"
import type { GetApiMeProfileOut } from "@sjtu-ow/api"

const user = { id: 7, nickname: "成员", email: "member@example.test", admin: false, superuser: false, caps: [], email_verified: true, is_sjtu: true, can_comment: true, can_submit_article: true }
const rank = { score: null, label: "未定级", is_expired: false }
const profile: GetApiMeProfileOut = {
  version: 1, avatar_image_id: null, default_avatar_image_id: null, avatar_can_upload: true, avatar_denied: "", avatar_turned_down: null, max_game_accounts: 5, profile_gaps: [], waiting_letters: 0, deletion_blockers: [],
  id: 7, nickname: "成员", email: user.email, is_sjtu: true,
  motto: "原宣言", main_role: "tank", flex_roles: "support", show_rank: false, show_contacts: false, namecard: "", heroes: [],
  is_complete: true,
  public_ranks: { tank: rank, damage: rank, support: rank },
  game_accounts: [{ id: 8, version: 1, saved: [], saved_at: "2026-10-11T00:00:00Z", battletag: "Player#12345", rank_tank: 0, rank_damage: null, rank_support: 40, tank_label: "青铜 5", damage_label: "未定级", support_label: "前 500", ranks_updated_at: "2026-10-11T00:00:00Z" }],
  contacts: [{ id: 9, version: 1, saved: [], saved_at: "2026-10-11T00:00:00Z", type: "qq", type_label: "QQ", value: "12345678", created_at: "2026-10-11T00:00:00Z" }],
}

async function page(url: string, overrides: Record<string, unknown> = {}) {
  const asked: string[] = []
  const response = await handle({ method: "GET", url, headers: { get: () => null } }, {
    apiBase: "http://api.test",
    fetch: async (input, init) => {
      expect(init?.method ?? "GET").toBe("GET")
      const path = new URL(String(input)).pathname
      asked.push(path)
      if (path === "/api/session") return Response.json({ user })
      if (path === "/api/me/profile") return Response.json({ ...profile, ...overrides })
      if (path === "/api/me/registrations") return Response.json({ individual_signups: [] })
      throw new Error("unexpected endpoint " + path)
    },
  })
  return { ...response, asked }
}

test("profile SSR merges basic info, game accounts and contacts into one page", async () => {
  const response = await page("/me/", { version: undefined })
  expect(response.status).toBe(200)
  const body = String(response.body)
  const mainHtml = body.match(/<main[\s\S]*?<\/main>/)?.[0] ?? ""
  const mainText = mainHtml.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ")
  expect(body).toContain("个人资料 · SJTU-OW")
  expect(mainHtml).toContain("暂时无法保存")
  expect(mainHtml).toContain('name="show_rank"')
  expect(mainHtml).not.toMatch(/name="show_rank"[^>]*checked/)
  expect(mainText).toContain("Player#12345")
  expect(mainText).toContain("青铜")
  expect(mainText).toContain("未定级")
  expect(mainText).toContain("前 500")
  expect(mainText).toContain("12345678")
  expect(response.asked.filter((path) => path !== "/api/session")).toEqual(["/api/me/profile"])
}, 15000)

test("legacy personal sub-routes redirect to merged anchors", async () => {
  for (const [from, to] of [
    ["/me/game-accounts/", "/me/#game-accounts"],
    ["/me/contacts/", "/me/#contacts"],
    ["/me/security/", "/me/registrations/#account"],
  ] as const) {
    const res = await page(from)
    expect([res.status, res.headers.location]).toEqual([301, to])
  }
})

test("registrations page includes account security actions without email-change card or announcements endpoint (359)", async () => {
  const response = await page("/me/registrations/")
  expect(response.status).toBe(200)
  expect(response.body).toContain("我的报名与账号")
  expect(response.body).not.toContain("修改邮箱")
  expect(response.body).not.toContain("用于接收网站通知。")
  expect(response.body).toContain("注销账号")
  expect(response.body).toContain("/assets/ow/avatars/")
  expect(response.asked.filter((path) => path !== "/api/session")).toEqual(["/api/me/registrations"])
})

test("absence of deletion preflight is not treated as permission to delete", async () => {
  const response = await page("/me/delete/", { deletion_blockers: undefined })
  expect(response.status).toBe(200)
  expect(response.body).toContain("暂时无法确认账号状态")
  expect(response.body).not.toContain("确认注销</button>")
  const blocked = await page("/me/delete/", { deletion_blockers: ["请先转交队长。"] })
  expect(blocked.body).toContain("请先转交队长。")
  expect(blocked.body).not.toContain("确认注销</button>")
})

test("malformed editable values fail closed rather than becoming false or null writes", async () => {
  const response = await page("/me/", { show_rank: null })
  expect(response.status).toBeGreaterThanOrEqual(500)
})

test("the profile page offers the name card background: a live preview and one radio per official banner (328)", async () => {
  const auto = await page("/me/")
  const html = String(auto.body)
  expect(html).toContain('id="namecard"')
  expect(html).toContain('data-namecard')
  expect(html).toContain('/assets/ow/avatars/')
  expect(html).not.toContain("资料尚未完整")
  expect(html.match(/<input type="radio" name="namecard"/g)).toHaveLength(42)
  expect(html).toMatch(/<input type="radio" name="namecard" value="" checked>/)
  expect(html).toContain("自动分配")
  const chosen = String((await page("/me/", { namecard: "kiriko" })).body)
  expect(chosen).toMatch(/<input type="radio" name="namecard" value="kiriko" checked>/)
  expect(chosen).toContain('src="/assets/ow/banners/kiriko-1200.webp"')
  expect(chosen).not.toMatch(/<input type="radio" name="namecard" value="" checked>/)
})

test("the profile page offers the optional Overwatch in-game style signature hero picker (0..3 heroes, 55 roster tiles, 372)", async () => {
  const empty = String((await page("/me/", { heroes: [] })).body)
  expect(empty).toContain('id="heroes"')
  expect(empty).toContain("data-hero-picker")
  expect(empty).toContain("HERO SELECT")
  expect(empty.match(/data-hero-tile="/g)).toHaveLength(55)
  expect(empty.match(/data-hero-slot-empty/g)).toHaveLength(3)
  expect(empty).not.toContain("data-hero-clear")

  const picked = String((await page("/me/", { heroes: ["源氏", "安娜", "温斯顿"] })).body)
  expect(picked).toContain('data-hero-slot="genji"')
  expect(picked).toContain('data-hero-slot="ana"')
  expect(picked).toContain('data-hero-slot="winston"')
  expect(picked.match(/data-hero-slot-empty/g) ?? []).toHaveLength(0)
  expect(picked).toContain("data-hero-clear")
})

