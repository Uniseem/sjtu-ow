import { describe, expect, test } from "vitest"
import { handle } from "../server"
import { memberPlay } from "./team-domain"
import { heroBanner } from "@sjtu-ow/shared/pictures"
import type { GetApiMembersOut, GetApiMembersIdOut } from "@sjtu-ow/api"

const hiddenRank = { score: null, label: "未定级", is_expired: false }
const platRank = { score: 18, label: "白金 2", is_expired: false }
const diamondRank = { score: 24, label: "钻石 1", is_expired: false }
const emeraldRank = { score: 42, label: "翡翠 4", is_expired: false }

function makeMemberCard(overrides: Partial<GetApiMembersOut["members"][number]> = {}): GetApiMembersOut["members"][number] {
  return {
    avatar_image_id: null,
    default_avatar_image_id: null,
    user_id: 1,
    number: 1,
    nickname: "星野",
    motto: "周末晚上在线，欢迎约局。",
    main_role: "",
    roles: ["tank", "support"],
    ranks: { tank: platRank, damage: hiddenRank, support: diamondRank },
    groups: [],
    titles: [],
    namecard: "",
    ...overrides,
  }
}

async function renderPath(url: string, endpoints: Record<string, unknown>) {
  return handle({ method: "GET", url, headers: { get: () => null } }, {
    apiBase: "http://api.test",
    fetch: async (input) => {
      const target = new URL(String(input))
      if (target.pathname === "/api/session") return Response.json({ user: null })
      const key = target.pathname + target.search
      const data = endpoints[key] ?? endpoints[target.pathname]
      if (!data) throw new Error(`unexpected ${key}`)
      return Response.json(data)
    },
  })
}

function mainOf(html: string): string {
  const match = html.match(/<main[^>]*>[\s\S]*<\/main>/)
  return (match?.[0] ?? html).replace(/<!--[\s\S]*?-->/g, "")
}

describe("memberPlay multi-role and rank selection", () => {
  test("picks highest rank across selected roles when main_role is empty (including emerald)", () => {
    const play = memberPlay({
      main_role: "",
      roles: ["tank", "support"],
      ranks: { tank: platRank, damage: hiddenRank, support: diamondRank },
    })
    expect(play.roles.map((r) => [r.code, r.main])).toEqual([["tank", false], ["support", false]])
    expect(play.main_rank).toEqual({ label: "钻石 1", role_label: "支援", stale: false })

    // Emerald (score 42 -> strength 21) outranks Platinum (18 -> 18) but trails Diamond (24 -> 29).
    const emPlay = memberPlay({
      main_role: "",
      roles: ["tank", "damage"],
      ranks: { tank: platRank, damage: emeraldRank, support: hiddenRank },
    })
    expect(emPlay.main_rank).toEqual({ label: "翡翠 4", role_label: "输出", stale: false })

    const diaOverEm = memberPlay({
      main_role: "",
      roles: ["damage", "support"],
      ranks: { tank: hiddenRank, damage: emeraldRank, support: diamondRank },
    })
    expect(diaOverEm.main_rank).toEqual({ label: "钻石 1", role_label: "支援", stale: false })
  })

  test("falls back to other selected roles if the first role is unranked, and to any ranked role when none selected", () => {
    const secondRanked = memberPlay({
      main_role: "",
      roles: ["tank", "damage"],
      ranks: { tank: hiddenRank, damage: emeraldRank, support: hiddenRank },
    })
    expect(secondRanked.main_rank).toEqual({ label: "翡翠 4", role_label: "输出", stale: false })

    const noRolesSelected = memberPlay({
      main_role: "",
      roles: [],
      ranks: { tank: hiddenRank, damage: hiddenRank, support: diamondRank },
    })
    expect(noRolesSelected.main_rank).toEqual({ label: "钻石 1", role_label: "支援", stale: false })

    const hiddenAll = memberPlay({
      main_role: "",
      roles: ["tank", "support"],
      ranks: { tank: hiddenRank, damage: hiddenRank, support: hiddenRank },
    })
    expect(hiddenAll.main_rank).toBeNull()
  })

  test("respects legacy main_role by placing it first and marking it main", () => {
    const legacy = memberPlay({
      main_role: "support",
      roles: ["tank", "support"],
      ranks: { tank: diamondRank, damage: hiddenRank, support: platRank },
    })
    expect(legacy.roles.map((r) => [r.code, r.main])).toEqual([["support", true], ["tank", false]])
    expect(legacy.main_rank).toEqual({ label: "白金 2", role_label: "支援", stale: false })
  })
})

describe("SSR /members/ name cards and /members/<id>/ career head", () => {
  test("the wall shows everyone as a plain identity card: face, name, positions and their emblems (347)", async () => {
    const card = makeMemberCard({ avatar_image_id: 99, groups: [], titles: [] })
    const roster: GetApiMembersOut = {
      banner_image_id: null,
      sections: [],
      members: [card],
      total: 1,
      role: "",
      filtering: false,
    }
    const res = await renderPath("/members/", { "/api/members": roster })
    expect(res.status).toBe(200)
    const html = mainOf(res.body)
    expect(html).not.toContain('aria-label="成员分组"')
    // 347 (the user): no team posts and no banner on the wall — teams have
    // their own page; a member here is an identity.
    expect(html).toContain('<ul class="c-members">')
    expect(html).toContain('class="c-member"')
    expect(html).not.toContain("c-namecard__art")
    expect(html).not.toContain("c-namecard__title")
    expect(html).toContain("/media/r/99/fill-288x288.webp")
    const cards = html.slice(html.indexOf('<ul class="c-members">'))
    expect(cards).toContain('class="c-roleicon c-roleicon--tank"')
    expect(cards).toContain('class="c-roleicon c-roleicon--support"')
    // Damage is not one of their positions: no icon on the card.
    expect(cards).not.toContain("c-roleicon--damage")
    expect(html).toContain('src="/assets/ow/ranks/platinum.webp"')
    expect(html).toContain('src="/assets/ow/ranks/diamond.webp"')
    expect(html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ")).toContain("钻石 1")
    expect(html).not.toMatch(/\sstyle=/)
  })

  test("only the management group gets a block; other groups do not; no position filter (347)", async () => {
    const officer = makeMemberCard({ user_id: 3, groups: ["管理组"], titles: ["社长", "赛事"] })
    const player = makeMemberCard({ user_id: 4, nickname: "普通成员", groups: ["校队"], titles: ["队员"] })
    const sections = [
      { id: 1, name: "管理组", description: "", entries: [{ titles: ["社长"], member: officer }] },
      { id: 2, name: "校队", description: "代表交大出战", entries: [{ titles: ["队员"], member: player }] },
    ]
    const unfiltered = await renderPath("/members/", {
      "/api/members": { banner_image_id: null, sections, members: [officer, player], total: 2, role: "", filtering: false } satisfies GetApiMembersOut,
    })
    const html = mainOf(unfiltered.body)
    expect(html).not.toContain('aria-label="成员分组"')
    // The management group, with the post on its own plate.
    expect(html).toContain('<ul class="c-officers">')
    expect(html).toContain('class="c-officer"')
    expect(html).toMatch(/<p class="c-officer__post" title="社长">社长<\/p>/)
    // The team group gets no block and hands nobody a post.
    expect(html).not.toContain("校队")
    expect(html).not.toContain("队员")
    expect(html).toContain("全体成员")
    expect(html).not.toContain("data-member-filter")
    expect(html).not.toContain("按常用位置筛选")
    const oldLink = mainOf((await renderPath("/members/?role=support", {
      "/api/members": { banner_image_id: null, sections, members: [officer, player], total: 2, role: "", filtering: false } satisfies GetApiMembersOut,
    })).body)
    expect(oldLink).toContain('class="c-officer"')
    expect(oldLink).toContain('<ul class="c-members">')
    expect(oldLink).not.toContain("data-member-filter")
  })

  test("a chosen name card background shows on the member page; an unknown one falls back (328)", async () => {
    const chosen = makeMemberCard({ user_id: 8, namecard: "tracer" })
    const odd = makeMemberCard({ user_id: 9, namecard: "not-a-hero" })
    // 347: the wall no longer paints banners, so the pick only shows on the
    // member's own page.
    const wall = mainOf((await renderPath("/members/", { "/api/members": { banner_image_id: null, sections: [], members: [chosen, odd], total: 2, role: "", filtering: false } satisfies GetApiMembersOut })).body)
    expect(wall).not.toContain("c-namecard__art")
    const page: GetApiMembersIdOut = { card: chosen, groups: [], articles: [], game_accounts: [], contacts: [], article_count: 0, is_owner: false }
    const head = mainOf((await renderPath("/members/8/", { "/api/members/8": page })).body)
    expect(head).toContain('<img class="c-career__art" src="/assets/ow/banners/tracer-1200.webp"')
    const oddPage: GetApiMembersIdOut = { card: odd, groups: [], articles: [], game_accounts: [], contacts: [], article_count: 0, is_owner: false }
    const oddHead = mainOf((await renderPath("/members/9/", { "/api/members/9": oddPage })).body)
    expect(oddHead).toContain(`src="${heroBanner(9)}"`)
    expect(oddHead).not.toContain("not-a-hero")
  })

  test("member detail head is the career strip: banner, framed icon, every position's emblem", async () => {
    const page: GetApiMembersIdOut = {
      card: makeMemberCard({ user_id: 5, avatar_image_id: null }),
      groups: [],
      articles: [],
      game_accounts: [],
      contacts: [{ type: "qq", type_label: "", value: "742819001" }],
      article_count: 0,
      is_owner: false,
    }
    const res = await renderPath("/members/5/", { "/api/members/5": page })
    expect(res.status).toBe(200)
    const html = mainOf(res.body)
    expect(html).toContain('<header class="c-career is-night" data-member-head>')
    expect(html).toMatch(/class="c-career__art" src="\/assets\/ow\/banners\/[a-z]+-1200\.webp"/)
    // Tank chosen and ranked, damage unranked, support chosen and ranked.
    expect(html).toContain('src="/assets/ow/ranks/platinum.webp"')
    expect(html).toContain('src="/assets/ow/ranks/division-2.webp"')
    expect(html).toContain('<span class="c-emblem c-emblem--none">未定级</span>')
    expect(html).not.toContain("c-tone-hue")
    expect(html).toMatch(/\/assets\/ow\/avatars\/[a-z0-9-]+\.webp/)
    expect(html).toContain('<span class="c-tag">QQ</span>')
    expect(html).toContain("742819001")
    expect(html).not.toContain("0 篇")
    expect(html).not.toMatch(/\sstyle=/)
  })

  test("teams page omits fabricated tactical numbers and placeholder honor tags", async () => {
    const res = await renderPath("/teams/", {
      "/api/teams": {
        teams: [
          {
            id: 1,
            slug: "sjtu-varsity",
            name: "SJTU 校队一队",
            badge: "校队主力",
            tagline: "",
            honors: [],
            roster: [
              { id: 1, user_id: 101, name: "真实成员", game_id: "", role: "tank", captain: true, heroes: ["温斯顿"], avatar_image_id: null, default_avatar_image_id: null, note: "" },
            ],
          },
        ],
      },
    })
    expect(res.status).toBe(200)
    const html = mainOf(res.body)
    expect(html).not.toContain("I-01")
    expect(html).not.toContain("II-01")
    expect(html).not.toContain("多位置补位")
    expect(html).not.toContain("日常训练梯队")
  })
})
