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
    heroes: [],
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
  test("the wall shows everyone as the banner name card, without a post (347/348)", async () => {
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
    // The game's name card: official hero banner, framed icon, and per
    // position the official role icon with its official tier emblem.
    expect(html).toContain('<ul class="c-namecards">')
    expect(html).toContain('class="c-namecard c-namecard--list"')
    expect(html).toMatch(/class="c-namecard__art" src="\/assets\/ow\/banners\/[a-z]+-1200\.webp"/)
    expect(html).toContain("/media/r/99/fill-288x288.webp")
    // 347: nobody on the wall is given a post they do not hold.
    expect(html).not.toContain("c-namecard__title")
    const cards = html.slice(html.indexOf('<ul class="c-namecards">'))
    expect(cards).toContain('class="c-roleicon c-roleicon--tank"')
    expect(cards).toContain('class="c-roleicon c-roleicon--support"')
    // Damage is not one of their positions: no icon on the card.
    expect(cards).not.toContain("c-roleicon--damage")
    expect(html).toContain('src="/assets/ow/ranks/platinum.webp"')
    expect(html).toContain('src="/assets/ow/ranks/diamond.webp"')
    expect(html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ")).toContain("钻石 1")
    expect(html).not.toMatch(/\sstyle=/)
  })

  test("filled public ranks always appear on the name card even when not checked in usual positions (359)", async () => {
    const card = makeMemberCard({
      main_role: "support",
      roles: ["support"],
      ranks: {
        tank: { score: 43, label: "翡翠 3", is_expired: false },
        damage: { score: 41, label: "翡翠 5", is_expired: false },
        support: { score: 45, label: "翡翠 1", is_expired: false },
      },
    })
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
    expect(html).toContain("c-roleicon--tank")
    expect(html).toContain("c-roleicon--damage")
    expect(html).toContain("c-roleicon--support")
    expect(html.match(/src="\/assets\/ow\/ranks\/emerald\.webp"/g)).toHaveLength(3)
  })

  test("three-role (flex) member card shows only the normal three positions without a leading open-queue icon (356)", async () => {
    const flexMember = makeMemberCard({
      user_id: 45,
      nickname: "千帆",
      main_role: "flex",
      roles: ["tank", "damage", "support"],
      ranks: {
        tank: { score: 13, label: "黄金 2", is_expired: false },
        damage: { score: 15, label: "白金 5", is_expired: false },
        support: { score: 11, label: "黄金 4", is_expired: false },
      },
    })
    const roster: GetApiMembersOut = {
      banner_image_id: null,
      sections: [{ id: 1, name: "管理组", description: "", entries: [{ titles: ["社长"], member: flexMember }] }],
      members: [flexMember],
      total: 1,
      role: "",
      filtering: false,
    }
    const res = await renderPath("/members/", { "/api/members": roster })
    expect(res.status).toBe(200)
    const html = mainOf(res.body)
    expect(html).not.toContain("c-roleicon--open")
    expect(html).not.toContain('title="全能"')
    const wallHtml = html.slice(html.indexOf('<ul class="c-namecards">'))
    expect(wallHtml).toContain('class="c-roleicon c-roleicon--tank"')
    expect(wallHtml).toContain('class="c-roleicon c-roleicon--damage"')
    expect(wallHtml).toContain('class="c-roleicon c-roleicon--support"')
    expect(wallHtml.indexOf("c-roleicon--tank")).toBeLessThan(wallHtml.indexOf("c-roleicon--damage"))
    expect(wallHtml.indexOf("c-roleicon--damage")).toBeLessThan(wallHtml.indexOf("c-roleicon--support"))
  })

  test("only the management group gets a block, with the post on its card; other groups do not; no position filter (347)", async () => {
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
    // The management group's own block, the post on its name card.
    expect(html).toContain('<ul class="c-namecards c-namecards--group">')
    expect(html).toContain('class="c-namecard c-namecard--group"')
    expect(html).toMatch(/<p class="c-namecard__title" title="社长">社长<\/p>/)
    // The team group gets no block and hands nobody a post.
    expect(html).not.toContain("校队")
    expect(html).not.toContain("队员")
    expect(html).toContain("全体成员")
    expect(html).not.toContain("data-member-filter")
    expect(html).not.toContain("按常用位置筛选")
    const oldLink = mainOf((await renderPath("/members/?role=support", {
      "/api/members": { banner_image_id: null, sections, members: [officer, player], total: 2, role: "", filtering: false } satisfies GetApiMembersOut,
    })).body)
    expect(oldLink).toContain("c-namecard--group")
    expect(oldLink).toContain('<ul class="c-namecards">')
    expect(oldLink).not.toContain("data-member-filter")
  })

  test("a chosen name card background shows on the wall and the member page; an unknown one falls back (328)", async () => {
    const chosen = makeMemberCard({ user_id: 8, namecard: "tracer" })
    const odd = makeMemberCard({ user_id: 9, namecard: "not-a-hero" })
    const wall = mainOf((await renderPath("/members/", { "/api/members": { banner_image_id: null, sections: [], members: [chosen, odd], total: 2, role: "", filtering: false } satisfies GetApiMembersOut })).body)
    expect(wall).toContain('src="/assets/ow/banners/tracer-1200.webp"')
    expect(wall).toContain(`src="${heroBanner(9)}"`)
    expect(wall).not.toContain("not-a-hero")
    const page: GetApiMembersIdOut = { card: chosen, groups: [], articles: [], game_accounts: [], contacts: [], article_count: 0, is_owner: false }
    const head = mainOf((await renderPath("/members/8/", { "/api/members/8": page })).body)
    expect(head).toContain('<img class="c-career__art" src="/assets/ow/banners/tracer-1200.webp"')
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
    expect(html).toContain('<div class="c-curtain">')
    expect(html).toMatch(/class="c-career__art" src="\/assets\/ow\/banners\/[a-z]+-1200\.webp"/)
    // Tank chosen and ranked, damage unranked, support chosen and ranked.
    expect(html).toContain('src="/assets/ow/ranks/platinum.webp"')
    expect(html).toContain('src="/assets/ow/ranks/division-2.webp"')
    expect(html).toContain('<span class="c-emblem c-emblem--none">未定级</span>')
    expect(html).not.toContain("c-tone-hue")
    expect(html).toMatch(/\/assets\/ow\/avatars\/[a-z0-9-]+\.webp/)
    expect(html).toContain('<span class="c-tag">QQ</span>')
    expect(html).toContain("742819001")
    expect(html).toContain('data-copy-contact')
    expect(html).toContain('aria-label="复制QQ 742819001"')
    expect(html).not.toContain("0 篇")
    expect(html).not.toMatch(/\sstyle=/)
  })

  test("member detail renders right-hand copy buttons for every public game ID and contact row (363)", async () => {
    const page: GetApiMembersIdOut = {
      card: makeMemberCard({ user_id: 2, nickname: "星河" }),
      groups: [],
      articles: [],
      game_accounts: [
        { battletag: "星河#56731", rank_tank: "翡翠 3", rank_damage: "翡翠 5", rank_support: "翡翠 1" },
        { battletag: "AltGenji", rank_tank: "未定级", rank_damage: "未定级", rank_support: "未定级" },
      ],
      contacts: [{ type: "wechat", type_label: "微信", value: "sjtu_ow_player" }],
      article_count: 0,
      is_owner: false,
    }
    const res = await renderPath("/members/2/", { "/api/members/2": page })
    expect(res.status).toBe(200)
    const html = mainOf(res.body)
    expect(html).toContain("星河#56731</h3>")
    expect(html).toContain('aria-label="复制游戏 ID 星河#56731"')
    expect(html).toContain('aria-label="复制游戏 ID AltGenji"')
    expect(html.match(/data-copy-game-id/g)).toHaveLength(2)
    expect(html).toContain('aria-label="复制微信 sjtu_ow_player"')
    expect(html.match(/data-copy-contact/g)).toHaveLength(1)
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

  test("member detail renders signature heroes strip when chosen and omits it when empty (372)", async () => {
    const withHeroes = await renderPath("/members/42/", {
      "/api/members/42": {
        card: makeMemberCard({ user_id: 42, nickname: "刀客", heroes: ["源氏", "安娜", "温斯顿"] }),
        groups: [],
        articles: [],
        game_accounts: [],
        contacts: [],
        article_count: 0,
        is_owner: false,
      },
    })
    expect(withHeroes.status).toBe(200)
    const html = mainOf(withHeroes.body)
    expect(html).toContain("data-member-heroes")
    expect(html).toContain("/assets/ow/avatars/genji.webp")
    expect(html).toContain("/assets/ow/avatars/ana.webp")
    expect(html).toContain("/assets/ow/avatars/winston.webp")
    expect(html).not.toMatch(/\sstyle=/)

    const withoutHeroes = await renderPath("/members/43/", {
      "/api/members/43": {
        card: makeMemberCard({ user_id: 43, nickname: "随缘", heroes: [] }),
        groups: [],
        articles: [],
        game_accounts: [],
        contacts: [],
        article_count: 0,
        is_owner: false,
      },
    })
    expect(withoutHeroes.status).toBe(200)
    expect(mainOf(withoutHeroes.body)).not.toContain("data-member-heroes")
  })
})
