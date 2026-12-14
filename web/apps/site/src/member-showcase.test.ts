import { describe, expect, test } from "vitest"
import { handle } from "../server"
import { memberPlay } from "./team-domain"
import { normalizeDeepTone, relativeLuminance, rgbCss, samplePixels } from "./card-tone"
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

describe("card-tone sampling and deep contrast normalization", () => {
  test("clamps bright/saturated/neutral inputs into deep high-contrast dark tones", () => {
    const samples: [number, number, number][] = [
      [255, 255, 255],
      [255, 240, 80],
      [245, 55, 45],
      [75, 215, 250],
      [0, 0, 0],
      [140, 140, 140],
    ]
    for (const [r, g, b] of samples) {
      const deep = normalizeDeepTone(r, g, b)
      expect(relativeLuminance(deep)).toBeLessThanOrEqual(0.095)
      expect(relativeLuminance(deep)).toBeGreaterThanOrEqual(0.045)
      expect(rgbCss(deep)).toMatch(/^rgb\(\d+ \d+ \d+\)$/)
    }
    const neutral = normalizeDeepTone(210, 210, 210)
    expect(Math.max(...neutral) - Math.min(...neutral)).toBeLessThanOrEqual(8)
  })

  test("dampens pale peach skin pixels so hero armor/energy accents define the card tone", () => {
    const w = 10
    const h = 10
    const buf = new Uint8ClampedArray(w * h * 4)
    for (let i = 0; i < w * h; i++) {
      const idx = i * 4
      // 84% warm peach skin (s ~ 0.56), 16% cobalt-teal armor (s ~ 0.70)
      if (i < 84) {
        buf[idx] = 232; buf[idx + 1] = 158; buf[idx + 2] = 122; buf[idx + 3] = 255
      } else {
        buf[idx] = 38; buf[idx + 1] = 128; buf[idx + 2] = 215; buf[idx + 3] = 255
      }
    }
    const tone = samplePixels(buf, w, h, "all")!
    expect(tone[2]).toBeGreaterThan(tone[0])
  })

  test("samples distinct edge regions (left vs bottom) and skips transparent pixels", () => {
    const w = 10
    const h = 10
    const buf = new Uint8ClampedArray(w * h * 4)
    for (let y = 0; y < h; y++) {
      for (let x = 0; x < w; x++) {
        const i = (y * w + x) * 4
        const isLeft = x < 4
        const isBottom = y >= 6
        if (isLeft && !isBottom) {
          buf[i] = 40; buf[i + 1] = 120; buf[i + 2] = 240; buf[i + 3] = 255
        } else if (isBottom && !isLeft) {
          buf[i] = 230; buf[i + 1] = 80; buf[i + 2] = 50; buf[i + 3] = 255
        } else {
          buf[i] = 120; buf[i + 1] = 120; buf[i + 2] = 120; buf[i + 3] = 255
        }
      }
    }
    const leftTone = samplePixels(buf, w, h, "left")!
    const bottomTone = samplePixels(buf, w, h, "bottom")!
    expect(leftTone[2]).toBeGreaterThan(leftTone[0])
    expect(bottomTone[0]).toBeGreaterThan(bottomTone[2])

    const transparent = new Uint8ClampedArray(w * h * 4)
    expect(samplePixels(transparent, w, h, "all")).toBeNull()
  })
})

describe("SSR /members/ and /members/<id>/ cinematic card rendering", () => {
  test("renders wide cards with all selected roles, highest rank, and hides empty group nav", async () => {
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
    expect(html).toContain("c-mgrid c-mgrid--wide")
    // 325: the Overwatch-site hero card, no tone wash and no #number.
    expect(html).toContain('class="c-mcard c-mcard--wide"')
    expect(html).not.toContain("c-mcard__no")
    expect(html).toContain("坦克")
    expect(html).toContain("支援")
    expect(html.replace(/<[^>]+>/g, " ").replace(/\s+/g, " ")).toContain("钻石 1")
    expect(html).not.toMatch(/\sstyle=/)
  })

  test("renders poster group cards unfiltered and hides group nav while filtering", async () => {
    const card = makeMemberCard({ user_id: 3, groups: ["运营组"], titles: ["社长", "赛事"] })
    const section = { id: 1, name: "运营组", description: "负责日常运维", entries: [{ titles: ["社长"], member: card }] }
    const unfiltered = await renderPath("/members/", {
      "/api/members": { banner_image_id: null, sections: [section], members: [card], total: 1, role: "", filtering: false } satisfies GetApiMembersOut,
    })
    const html = mainOf(unfiltered.body)
    expect(html).not.toContain('aria-label="成员分组"')
    expect(html).toContain("c-mgrid c-mgrid--poster")
    expect(html).toContain('class="c-mcard c-mcard--poster"')
    expect(html).toContain('<span class="c-mcard__tag">社长</span>')
    expect(html).not.toContain("按加入先后编号")
    expect(html).not.toContain("c-pagehead__meta")

    const filtered = await renderPath("/members/?role=support", {
      "/api/members?role=support": { banner_image_id: null, sections: [section], members: [card], total: 1, role: "support", filtering: true } satisfies GetApiMembersOut,
    })
    const fHtml = mainOf(filtered.body)
    expect(fHtml).not.toContain('aria-label="成员分组"')
    expect(fHtml).not.toContain("c-mcard--poster")
    expect(fHtml).toContain("c-mcard--wide")
    expect(fHtml).toMatch(/\/assets\/ow\/avatars\/[a-z0-9-]+\.webp/)
  })

  test("member detail hero uses c-stage--member, default hero avatar fallback, and zero inline styles", async () => {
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
    expect(html).toContain("c-stage c-stage--team c-stage--member c-tone-hue-")
    expect(html).toContain('data-tone="md-5"')
    expect(html).toContain("c-stage__img--right")
    expect(html).toMatch(/\/assets\/ow\/avatars\/[a-z0-9-]+\.webp/)
    expect(html).toContain('<span class="c-tag">QQ</span>')
    expect(html).toContain("742819001")
    expect(html).not.toContain("0 篇")
    expect(html).not.toMatch(/\sstyle=/)
  })

  test("static teams page omits fabricated tactical numbers and placeholder honor tags", async () => {
    const res = await renderPath("/teams/", {})
    expect(res.status).toBe(200)
    const html = mainOf(res.body)
    expect(html).not.toContain("I-01")
    expect(html).not.toContain("II-01")
    expect(html).not.toContain("多位置补位")
    expect(html).not.toContain("日常训练梯队")
  })
})
