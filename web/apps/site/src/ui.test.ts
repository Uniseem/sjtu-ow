import { createSSRApp, createStaticVNode, h, type Component } from "vue"
import { renderToString } from "vue/server-renderer"
import { expect, test } from "vitest"
import { existsSync, readFileSync, statSync } from "node:fs"
import { resolve } from "node:path"
import { coverPlaceholder, DEFAULT_OG_IMAGE, HERO_BANNERS, HOME_HERO_VIDEOS, HOME_KEY_ART, HERO_SLUGS, heroAvatarByName, heroAvatarPlaceholder, OFFICIAL_POSTER_COUNT, rankEmblem, SECTION_BANNERS, sectionCarousel, STAGE_WIDE_BANNERS } from "@sjtu-ow/shared/pictures"
import { ICONS } from "./icons"
import CAvatar from "@sjtu-ow/ui/CAvatar.vue"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import CField from "@sjtu-ow/ui/CField.vue"
import CPager from "@sjtu-ow/ui/CPager.vue"
import CRank from "@sjtu-ow/ui/CRank.vue"
import CRoleIcon from "@sjtu-ow/ui/CRoleIcon.vue"
import CPlay from "@sjtu-ow/ui/CPlay.vue"
import CProfileGaps from "@sjtu-ow/ui/CProfileGaps.vue"
import CStatus from "@sjtu-ow/ui/CStatus.vue"

import CPagehead from "@sjtu-ow/ui/CPagehead.vue"
import PostCard from "@sjtu-ow/ui/PostCard.vue"
import CTournamentCard from "@sjtu-ow/ui/CTournamentCard.vue"
import CStartsAt from "@sjtu-ow/ui/CStartsAt.vue"
import AuthWhy from "@sjtu-ow/ui/AuthWhy.vue"
import AuthBack from "@sjtu-ow/ui/AuthBack.vue"
import AuthLayout from "@sjtu-ow/ui/AuthLayout.vue"
import MeLayout from "@sjtu-ow/ui/MeLayout.vue"

const components: Record<string, Component> = { CAvatar, CEmpty, CField, CPager, CRank, CRoleIcon, CPlay, CProfileGaps, CStatus, CPagehead, PostCard, CTournamentCard, CStartsAt, AuthWhy, AuthBack, AuthLayout, MeLayout }
interface Fixture { component: string; props: Record<string, unknown>; html: string; control?: string; help?: string }
const fixtures: Fixture[] = [
  ...JSON.parse(readFileSync(new URL("./testdata/legacy-ui.json", import.meta.url), "utf8")),
  ...JSON.parse(readFileSync(new URL("./testdata/legacy-cards.json", import.meta.url), "utf8")),
]

// Attribute and class order, self-closing syntax, boolean attribute notation, fragment
// comments and whitespace are serializer details. Keep every tag, attribute,
// class, value and visible character otherwise (including ARIA and links).
function canonical(html: string): string {
  return html.replace(/<!--.*?-->/gs, "").replace(/<path([^>]*?)\s*\/>/g, "<path$1></path>").replace(/&amp;/g, "&").replace(/&#x27;|&#39;/g, "'")
    .replace(/<([\w-]+)((?:[^>"']|"[^"]*"|'[^']*')*)>/g, (_, tag, body: string) => {
      const attrs = [...body.replace(/\/$/, "").matchAll(/([\w:-]+)(?:="([^"]*)"|='([^']*)')?/g)]
        .map((m) => [m[1], m[2] ?? m[3] ?? ""])
        .map(([name, value]) => [name, name === "class" ? value.split(/\s+/).sort().join(" ") : value])
        .map(([name, value]) => `${name.toLowerCase()}=${value.replace(/\s+/g, " ").trim()}`).sort()
      return `<${tag}${attrs.length ? " " + attrs.join(" ") : ""}>`
    }).replace(/\s+/g, " ").replace(/> </g, "><").replace(/>\s+/g, ">").replace(/\s+</g, "<").trim()
}
async function paint(component: Component, props: Record<string, unknown>, fixture?: Fixture): Promise<string> {
  const slots = fixture?.control ? { default: () => createStaticVNode(fixture.control!, 1), ...(fixture.help ? { help: () => fixture.help } : {}) } : undefined
  return renderToString(createSSRApp({ render: () => h(component, props, slots) }))
}
for (const [i, fixture] of fixtures.entries()) {
  test(`old template parity ${i}: ${fixture.component} ${JSON.stringify(fixture.props)}`, async () => {
    // 302: account forms without an aside use one centered column.
    // 313/326: coverless PostCard & CTournamentCard fall back to the pre-downloaded official OW posters.
    let expected = fixture.component === "AuthLayout" && !fixture.props.why
      ? fixture.html.replace("grid items-start gap-12 lg:grid-cols-[minmax(0,28rem)_minmax(0,1fr)] lg:gap-24", "grid items-start gap-12 max-w-md mx-auto")
      : fixture.html
    if (fixture.component === "PostCard") {
      const article = fixture.props.article as { id: number; cover_image_id?: number | null; default_cover_image_id?: number | null }
      if (!article.cover_image_id && !article.default_cover_image_id) {
        expected = expected.replace(/\/static\/img\/placeholders\/cover-\d+\.svg/, coverPlaceholder(article.id, "article"))
      }
    } else if (fixture.component === "CTournamentCard") {
      const tournament = fixture.props.tournament as { id: number; cover_image_id?: number | null; default_cover_image_id?: number | null }
      if (!tournament.cover_image_id && !tournament.default_cover_image_id) {
        expected = expected.replace(/\/static\/img\/placeholders\/cover-\d+\.svg/, coverPlaceholder(tournament.id, "tournament"))
      }
    }
    // 325/326: no day/night scenes. The home page's default is the heroes key
    // art, each section head's its own official hero banner.
    if (fixture.component === "CPagehead" && !fixture.props.imageId) {
      const section = fixture.props.section as keyof typeof SECTION_BANNERS | "home"
      expected = section === "home"
        ? `<div class="c-hero-video" aria-hidden="true" data-hero-video><img class="c-hero-video__poster" src="${HOME_HERO_VIDEOS[0].poster}" alt="" width="1600" height="900" fetchpriority="high" decoding="async"></div>`
        // 347/361: a section head without an uploaded banner renders the active
        // slide of its 10-banner 2400w carousel (lazy-preloading subsequent slides on client).
        : `<div class="c-stage-carousel" aria-hidden="true"><img class="c-stage-carousel__slide is-active" src="${sectionCarousel(section)[0]}" alt="" width="2400" height="702" fetchpriority="high" decoding="async"></div>`
    }
    if (fixture.component === "CPagehead" && fixture.props.imageId) {
      expected = expected.replace(/>$/, ' decoding="async">')
    }
    // 315: MeLayout waiting-letters reminder removed; strip legacy waiting prop & banner from fixture.
    let props = fixture.props
    if (fixture.component === "MeLayout") {
      const { waiting: _w, ...rest } = fixture.props
      props = rest
      expected = expected.replace(/<div class="c-notice c-notice--info" role="status" data-held-reminder>[\s\S]*?<\/div>\s*<\/div>/, "")
      // 327: the content column carries the hook for its white section sheets.
      expected = expected.replace('class="flex min-w-0 flex-col gap-10"', 'class="c-me__main flex min-w-0 flex-col gap-6"')
      // 352: the foreground body sits inside .c-curtain so it sweeps over the sticky head.
      expected = expected
        .replace(/<\/header>\s*<div class="l-container/, '</header><div class="c-curtain"><div class="l-container')
        .replace(/<\/div>\s*<\/main>\s*$/, '</div></div></main>')
    }
    expect(canonical(await paint(components[fixture.component], props, fixture))).toBe(canonical(expected))
  })
}

test("the official art the site ships exists locally under public/assets/ow", () => {
  const pub = resolve(import.meta.dirname, "../public")
  const present = (rel: string, min = 300) => {
    const full = resolve(pub, rel.replace(/^\//, ""))
    expect(existsSync(full), `missing ${rel}`).toBe(true)
    expect(statSync(full).size).toBeGreaterThan(min)
  }
  expect(HERO_SLUGS.length).toBe(55)
  for (const [idx, slug] of HERO_SLUGS.entries()) {
    present(`/assets/ow/avatars/${slug}.webp`, 500)
    expect(heroAvatarPlaceholder(idx)).toMatch(/^\/assets\/ow\/avatars\/[a-z0-9-]+\.webp$/)
  }
  expect(heroAvatarByName("温斯顿")).toBe("/assets/ow/avatars/winston.webp")
  expect(heroAvatarByName("猎空")).toBe("/assets/ow/avatars/tracer.webp")
  expect(heroAvatarByName("雾子")).toBe("/assets/ow/avatars/kiriko.webp")
  for (let i = 1; i <= OFFICIAL_POSTER_COUNT; i++) present(`/assets/ow/posters/poster-${String(i).padStart(2, "0")}.webp`, 2000)
  // 326: events fall back to the posters too (the drawn tactical covers are gone).
  expect(coverPlaceholder(3, "tournament")).toMatch(/^\/assets\/ow\/posters\/poster-\d{2}\.webp$/)
  expect(coverPlaceholder(3, "tournament")).not.toBe(coverPlaceholder(3, "article"))
  expect(existsSync(resolve(pub, "assets/ow/tactical"))).toBe(false)
  // 328: the 41 banners a member may pick, each with its card and picker sizes.
  expect(HERO_BANNERS.length).toBe(41)
  for (const slug of HERO_BANNERS) {
    present(`/assets/ow/banners/${slug}-1200.webp`, 5000)
    present(`/assets/ow/banners/${slug}-400.webp`, 1000)
  }
  for (const src of Object.values(SECTION_BANNERS)) present(src, 20000)
  for (const slug of STAGE_WIDE_BANNERS) present(`/assets/ow/banners/${slug}-2400.webp`, 15000)
  for (const section of ["news", "tournaments", "teams", "members"] as const) {
    expect(sectionCarousel(section).length).toBe(10)
  }
  expect(HOME_HERO_VIDEOS.length).toBe(4)
  for (const clip of HOME_HERO_VIDEOS) {
    present(clip.src, 200000)
    present(clip.poster, 20000)
  }
  present(DEFAULT_OG_IMAGE, 15000)
  present(HOME_KEY_ART.src, 20000)
  for (const role of ["tank", "damage", "support", "open"]) present(`/assets/ow/roles/${role}.svg`)
  for (const tier of ["青铜", "白银", "黄金", "白金", "翡翠", "钻石", "大师", "宗师", "英杰"]) {
    const emblem = rankEmblem(`${tier} 3`)
    expect(emblem?.src, tier).toMatch(/^\/assets\/ow\/ranks\/[a-z]+\.webp$/)
    present(emblem!.src!)
  }
  for (let d = 1; d <= 5; d++) present(`/assets/ow/ranks/division-${d}.webp`)
  expect(rankEmblem("前 500")).toEqual({ tier: "前", division: "500", src: null })
  expect(rankEmblem("未定级")).toBeNull()
})
test("private or stopped avatars fall back; large and small avatars use their allowed rendition", async () => {
  const own = await paint(CAvatar, { person: { id: 7, nickname: "小", avatar_image_id: 99 }, size: "lg" })
  expect(own).toContain('/media/r/99/fill-176x176.webp')
  const pool = await paint(CAvatar, { person: { id: 7, nickname: "小", default_avatar_image_id: 88 }, size: "xs" })
  expect(pool).toContain('/media/r/88/fill-88x88.webp')
  const stopped = await paint(CAvatar, { person: { id: 7, nickname: "小", is_active: false, avatar_image_id: 99, default_avatar_image_id: 88 } })
  expect(stopped).not.toContain('<img')
  expect(stopped.replace(/<!--.*?-->/g, '')).toContain('>小</span>')
})
test("fields show only the first error and page numbers replace an existing query value", async () => {
  const html = await paint(CField, { label: "队名", errors: ["第一个错", "第二个错"] })
  expect(html).toContain('role="alert"')
  expect(html).toContain('第一个错')
  expect(html).not.toContain('第二个错')
  const pager = await paint(CPager, { page: 2, pages: 3, extraQuery: "q=x%26y&page=90" })
  expect(pager).not.toContain('page=90')
  expect(pager).toContain('q=x%26y&amp;page=3')
})
test("unknown image accounts and private ranks are never invented by display components", async () => {
  const html = await paint(CPlay, { profile: { roles: [], main_rank: null } })
  expect(html).not.toContain('c-rank')
  expect(html).not.toContain('c-play')
})

test("stage rack-focus animations use pure two-endpoint curves without intermediate stops or mid-pan filter:none teardowns (370)", () => {
  const css = readFileSync(resolve(import.meta.dirname, "../../../packages/styles/input.css"), "utf8")
  for (const name of ["c-stage-focus-initial", "c-stage-pan-initial", "c-stage-fade-in", "c-stage-focus-in", "c-stage-pan-in"]) {
    const m = new RegExp(`@keyframes\\s+${name}\\s*\\{([\\s\\S]*?)\\n\\}`).exec(css)
    expect(m, `missing @keyframes ${name}`).not.toBeNull()
    const body = m![1]
    expect(body).toContain("from")
    expect(body).toContain("to")
    // Intermediate percentage stops cause per-segment cubic-bezier braking hitches.
    expect(/^\s*\d+%\s*\{/m.test(body), `${name} must not have intermediate % stops`).toBe(false)
    expect(body).not.toContain("filter: none")
  }
})

test("stylesheets never ship 8MB HarmonyOS_SansSC_*.ttf network URLs (378)", () => {
  for (const rel of ["../../../packages/styles/input.css", "../../../packages/styles/error.css"]) {
    const css = readFileSync(resolve(import.meta.dirname, rel), "utf8")
    expect(css, `${rel} must not fetch multi-MB CJK TTF over network`).not.toContain("HarmonyOS_SansSC_")
    // Lightweight Latin/numeric faces (~153 KB) remain available.
    expect(css).toContain("/assets/fonts/harmonyos/HarmonyOS_Sans_Regular.ttf")
  }
})
