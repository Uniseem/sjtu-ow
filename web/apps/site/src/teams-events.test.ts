import { describe, expect, test } from "vitest"
import { handle } from "../server"
import type {
  GetApiSessionOut,
  GetApiMembersIdOut,
  GetApiTournamentsIdOut,
  GetApiTournamentsIdSignupOut,
} from "@sjtu-ow/api"

const joined = "2026-09-30T20:30:00Z"
const starts = "2026-10-11T16:30:00Z" // Shanghai: October 12, 00:30.
const hiddenRank = { score: null, label: "未定级", is_expired: false }
const zeroRank = { score: 0, label: "青铜 5", is_expired: false }
const privateGame = "OwnPlayer#1000"
const participantContact = "选手专用群 123456"
const missing = { error: { code: "not_found", message: "找不到这个页面" } }

type SessionUser = NonNullable<GetApiSessionOut["user"]>
type MockReply = { data: unknown; status?: number }

function session(): GetApiSessionOut {
  return {
    user: {
      avatar_image_id: null, default_avatar_image_id: null, avatar_can_upload: true,
      avatar_denied: "", avatar_turned_down: null, max_game_accounts: 5,
      profile_gaps: [], waiting_letters: 0, deletion_blockers: [],
      id: 41, nickname: "当前成员", email: "current@example.invalid",
      admin: false, superuser: false, caps: [], email_verified: true,
      is_sjtu: true, can_submit_article: true, can_comment: true,
    },
  }
}

function memberPage(): GetApiMembersIdOut {
  return {
    card: {
      avatar_image_id: null, default_avatar_image_id: null,
      user_id: 42, number: 2, nickname: "另一成员", motto: "公开宣言", main_role: "tank",
      roles: ["tank"], ranks: { tank: zeroRank, damage: hiddenRank, support: hiddenRank },
      groups: ["活动组"], titles: ["队员"], namecard: "", heroes: [],
    },
    groups: [{ id: 2, name: "活动组", titles: ["队员"] }],
    articles: [], game_accounts: [], contacts: [], article_count: 0, is_owner: false,
  }
}

function tournamentPage(): GetApiTournamentsIdOut {
  const tournament: NonNullable<GetApiTournamentsIdOut["tournament"]> = {
    id: 7, title: "十月活动", summary: "公开活动简介", description: "原始 Markdown",
    cover_image_id: null, default_cover_image_id: null, starts_at: starts,
    registration_opens_at: "2026-09-30T00:00:00Z", registration_closes_at: "2026-10-11T15:30:00Z",
    sjtu_only: false, status: "published", version: 4, created_at: joined, updated_at: joined,
  }
  return {
    tournament, phase: "open", phase_label: "报名中",
    pool: {
      total: 1, tank: 1, damage: 0, support: 1,
      entries: [{ avatar_image_id: null, signup_id: 81, user_id: 42, nickname: "散人同学", roles: ["tank", "support"] }],
    },
    viewer: {
      registration_open: true,
      my_signup: null, individual_problems: [], is_manager: false,
    },
    card: {
      id: 7, title: tournament.title, summary: tournament.summary, cover_image_id: null,
      default_cover_image_id: null, starts_at: starts, registration_opens_at: tournament.registration_opens_at,
      registration_closes_at: tournament.registration_closes_at,
      sjtu_only: false, status: "published", phase: "open", signup_count: 1,
    },
    body_html: "<h2>正式赛规</h2><p>服务端渲染的公开说明。</p>", default_cover_image_id: null,
    articles: [{ id: 14, title: "活动安排文章", slug: "event-plan", url: "/news/event-plan/", first_published_at: joined }],
  }
}

function individualForm(): GetApiTournamentsIdSignupOut {
  return {
    tournament: tournamentPage().tournament,
    game_accounts: [{ id: 121, battletag: privateGame, rank_tank: 0, rank_damage: null, rank_support: null }],
    my_signup: null,
    problems: [],
    can_submit: true,
    can_cancel: false,
  }
}

async function page(url: string, user: SessionUser | null, endpoints: Record<string, MockReply>) {
  const asked: string[] = []
  const result = await handle({ method: "GET", url, headers: { get: () => null } }, {
    apiBase: "http://api.test",
    fetch: async (input) => {
      const target = new URL(String(input))
      const key = target.pathname + target.search
      asked.push(key)
      if (target.pathname === "/api/session") return Response.json({ user })
      const reply = endpoints[key] ?? endpoints[target.pathname]
      if (!reply) throw new Error(`unexpected ${key}`)
      return Response.json(reply.data, { status: reply.status ?? 200 })
    },
  })
  return { ...result, asked }
}

function main(html: string): string {
  const match = html.match(/<main[^>]*>[\s\S]*<\/main>/)
  return (match?.[0] ?? html).replace(/<!--[\s\S]*?-->/g, "")
}

function text(html: string): string {
  return html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ").trim()
}

function select(html: string, id: string): string {
  const match = html.match(new RegExp(`<select[^>]*\\bid="${id}"[^>]*>[\\s\\S]*?<\\/select>`))
  return match?.[0] ?? ""
}

function selectedOption(html: string, value: number): string {
  const match = html.match(new RegExp(`<option[^>]*\\bvalue="${value}"[^>]*>`))
  return match?.[0] ?? ""
}

function checkedInput(html: string, value: string): string {
  const match = html.match(new RegExp(`<input[^>]*\\bvalue="${value}"[^>]*>`))
  return match?.[0] ?? ""
}

describe("SSR public/private member and database-backed squad projections", () => {
  test("empty teams showcase renders empty state from /api/teams without static placeholders", async () => {
    const result = await page("/teams/", null, { "/api/teams": { data: { teams: [] } } })
    expect(result.status).toBe(200)
    const visible = main(result.body)
    expect(visible).toContain("还没有公开展示的战队。")
    expect(visible).not.toContain("主坦位")
    expect(result.asked.sort()).toEqual(["/api/session", "/api/teams"].sort())
  })

  test("teams showcase links real users and renders custom avatars for fictional members", async () => {
    const result = await page("/teams/", null, {
      "/api/teams": {
        data: {
          teams: [
            {
              id: 1,
              slug: "sjtu-varsity",
              name: "SJTU 校队一队",
              badge: "校队主力",
              tagline: "",
              honors: ["高校赛四强"],
              roster: [
                {
                  id: 11,
                  user_id: 42,
                  name: "真实选手",
                  game_id: "RealTank#1234",
                  role: "tank",
                  captain: true,
                  heroes: ["温斯顿"],
                  avatar_image_id: 101,
                  default_avatar_image_id: null,
                  note: "",
                },
                {
                  id: 12,
                  user_id: null,
                  name: "虚构枪男",
                  game_id: "GuestDPS#7777",
                  role: "damage",
                  captain: false,
                  heroes: ["猎空"],
                  avatar_image_id: 202,
                  default_avatar_image_id: null,
                  note: "",
                },
              ],
            },
          ],
        },
      },
    })
    expect(result.status).toBe(200)
    const visible = main(result.body)
    expect(visible).toContain("SJTU 校队一队")
    expect(visible).toContain('href="/members/42/"')
    expect(visible).toContain("/media/r/101/fill-288x288.webp")
    expect(visible).toContain("虚构枪男")
    expect(visible).toContain("/media/r/202/fill-288x288.webp")
  })

  test("teams page renders independent coaching group division and filters by ?group=coach", async () => {
    const payload = {
      teams: [
        {
          id: 1,
          slug: "sjtu-varsity",
          name: "SJTU 校队一队",
          kind: "team",
          badge: "校队主力",
          tagline: "",
          honors: [],
          roster: [
            {
              id: 11,
              user_id: null,
              name: "首发主坦",
              game_id: "MainTank#1111",
              role: "tank",
              captain: true,
              heroes: ["莱因哈特"],
              avatar_image_id: null,
              default_avatar_image_id: null,
              note: "",
            },
          ],
        },
        {
          id: 2,
          slug: "sjtu-coaches",
          name: "SJTU 教练组",
          kind: "coach",
          badge: "赛训指导",
          tagline: "战术制定与复盘",
          honors: [],
          roster: [
            {
              id: 21,
              user_id: null,
              name: "金牌教练",
              game_id: "Coach#9999",
              role: "coach",
              captain: false,
              heroes: ["安娜"],
              avatar_image_id: null,
              default_avatar_image_id: null,
              note: "专注协同复盘",
            },
          ],
        },
      ],
    }
    const allRes = await page("/teams/", null, { "/api/teams": { data: payload } })
    expect(allRes.status).toBe(200)
    const allMain = main(allRes.body)
    expect(allMain).toContain("代表战队")
    expect(allMain).toContain("教练组")
    expect(allMain).toContain("SJTU 校队一队")
    expect(allMain).toContain("SJTU 教练组")
    expect(allMain).toContain("金牌教练")

    const coachOnly = await page("/teams/?group=coach", null, { "/api/teams": { data: payload } })
    expect(coachOnly.status).toBe(200)
    const coachMain = main(coachOnly.body)
    expect(coachMain).toContain("SJTU 教练组")
    expect(coachMain).toContain("金牌教练")
    expect(coachMain).not.toContain("SJTU 校队一队")
  })

  test("removed legacy team and scrim URLs return 404", async () => {
    for (const url of ["/teams/5/", "/teams/new/", "/scrims/8/"]) {
      const res = await page(url, null, {})
      expect(res.status).toBe(404)
    }
  })

  test("public member respects hidden ranks and does not obtain own profile/contact API", async () => {
    const member = memberPage()
    member.card.ranks = { tank: hiddenRank, damage: hiddenRank, support: hiddenRank }
    const result = await page("/members/42/", session().user, { "/api/members/42": { data: member } })
    expect(result.status).toBe(200)
    const visible = main(result.body)
    expect(visible).toContain("公开宣言")
    expect(visible).not.toContain("青铜 5")
    expect(visible).not.toContain("编辑资料")
    expect(visible).not.toContain(privateGame)
    expect(result.asked.sort()).toEqual(["/api/session", "/api/members/42"].sort())
  })

  test("inaccessible member profile remains 404 and does not disclose private fields", async () => {
    const result = await page("/members/999/", session().user, { "/api/members/999": { data: missing, status: 404 } })
    expect(result.status).toBe(404)
    expect(result.body).not.toContain(privateGame)
    expect(result.asked).not.toContain("/api/me/profile")
  })

  test("only owner projection reveals edit hints; rank zero is not treated as absent", async () => {
    const member = memberPage()
    member.card.user_id = 41
    member.card.nickname = "当前成员"
    member.card.motto = ""
    member.is_owner = true
    const result = await page("/members/41/", session().user, { "/api/members/41": { data: member } })
    expect(result.status).toBe(200)
    expect(main(result.body)).toContain("编辑资料")
    expect(main(result.body)).toContain("还没写个人宣言")
    expect(main(result.body)).toContain("青铜 5")
  })
})

describe("SSR activity projections and individual signup forms", () => {
  test("activity index loads from /api/tournaments in a single API call", async () => {
    const tournament = tournamentPage().card
    const result = await page("/tournaments/", null, {
      "/api/tournaments": { data: { groups: [{ phase: "open", label: "报名中", tournaments: [tournament] }] } },
    })
    expect(result.status).toBe(200)
    expect(main(result.body)).toContain('href="/tournaments/7/"')
    expect(result.asked.sort()).toEqual(["/api/session", "/api/tournaments"].sort())
  })

  test("visitor reads server-rendered activity rules and public pool, with login action", async () => {
    const result = await page("/tournaments/7/", null, { "/api/tournaments/7": { data: tournamentPage() } })
    expect(result.status).toBe(200)
    const visible = main(result.body)
    expect(visible).toContain("<h2>正式赛规</h2>")
    expect(visible).not.toContain("&lt;h2&gt;正式赛规")
    expect(visible).not.toContain("原始 Markdown")
    expect(visible).toContain("散人同学")
    expect(visible).toContain("登录后报名")
    expect(visible).toContain('href="/news/event-plan/"')
    expect(visible).toContain("2026.10.12 00:30")
    expect(visible).not.toContain(privateGame)
    expect(visible).not.toContain(participantContact)
    expect(result.asked.sort()).toEqual(["/api/session", "/api/tournaments/7"].sort())
  })

  test("member gets personal signup link; closed projection removes edit/cancel controls", async () => {
    const data = tournamentPage()
    const open = await page("/tournaments/7/", session().user, { "/api/tournaments/7": { data } })
    expect(open.status).toBe(200)
    expect(main(open.body)).toContain('href="/tournaments/7/signup/"')
    data.phase = "closed"
    data.phase_label = "已截止"
    data.card.phase = "closed"
    data.viewer.registration_open = false
    data.tournament!.registration_closes_at = "2026-10-10T16:30:00Z"
    data.card.registration_closes_at = data.tournament!.registration_closes_at
    data.viewer.my_signup = { id: 82, game_account_id: 121, roles: ["tank"], created_at: joined }
    const closed = await page("/tournaments/7/", session().user, { "/api/tournaments/7": { data } })
    expect(closed.status).toBe(200)
    const visible = main(closed.body)
    expect(visible).toContain("已报名")
    expect(visible).not.toContain("修改")
    expect(visible).not.toContain("取消报名")
  })

  test("cancelled activity retains detail and rules but exposes no signup action", async () => {
    const data = tournamentPage()
    data.tournament!.status = "cancelled"
    data.card.status = "cancelled"
    data.phase = "cancelled"
    data.phase_label = "已取消"
    data.viewer.registration_open = false
    const result = await page("/tournaments/7/", session().user, { "/api/tournaments/7": { data } })
    expect(result.status).toBe(200)
    const visible = main(result.body)
    expect(visible).toContain("这项活动已取消")
    expect(visible).toContain("正式赛规")
    expect(visible).not.toContain('href="/tournaments/7/signup/"')
  })

  test("personal registration keeps chosen account and existing role checkbox from actual signup", async () => {
    const form = individualForm()
    form.game_accounts.push({ id: 122, battletag: "ChosenOwn#2000", rank_tank: null, rank_damage: 10, rank_support: null })
    form.my_signup = { id: 82, game_account_id: 122, roles: ["damage"], created_at: joined }
    form.can_cancel = true
    const result = await page("/tournaments/7/signup/", session().user, { "/api/tournaments/7/signup": { data: form } })
    expect(result.status).toBe(200)
    const visible = main(result.body)
    expect(selectedOption(select(visible, "signup-account"), 122)).toMatch(/\bselected(?:\s|=|>)/)
    expect(checkedInput(visible, "damage")).toMatch(/\bchecked(?:\s|=|>)/)
    expect(visible).toContain("保存修改")
    expect(visible).toContain("返回活动")
  })

  test("personal signup gaps display actual missing items without leaking participant contact", async () => {
    const data = tournamentPage()
    data.viewer.is_manager = true
    data.tournament!.participant_contact = participantContact
    data.viewer.individual_problems = ["你的资料不完整（缺少游戏 ID、联系方式）"]
    const user = session().user!
    user.admin = true
    user.caps = ["tournaments.manage"]
    user.profile_gaps = [
      { label: "游戏 ID", href: "/me/game-accounts/", hint: "" },
      { label: "联系方式", href: "/me/contacts/", hint: "" },
    ]
    const detail = await page("/tournaments/7/", user, { "/api/tournaments/7": { data } })
    expect(text(main(detail.body))).toMatch(/去补全：\s*游戏 ID\s*、\s*联系方式/)
    expect(main(detail.body)).not.toContain(participantContact)
    const form = individualForm()
    form.problems = data.viewer.individual_problems
    form.game_accounts = []
    form.can_submit = false
    const signup = await page("/tournaments/7/signup/", user, { "/api/tournaments/7/signup": { data: form } })
    expect(text(main(signup.body))).toMatch(/去补全：\s*游戏 ID\s*、\s*联系方式/)
  })
})
