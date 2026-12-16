import { expect, test } from "vitest"
import { assetsForPage, assetsFromManifest, documentHTML, expandSSRManifest, type Assets } from "../server"
import { render } from "./entry-server"
import { sectionOf } from "./sections"
import { initial } from "./initial"
import { ICONS } from "./icons"

function at(user: unknown): Parameters<typeof render>[1] {
  return {
    apiBase: "http://api.test",
    // Pages ask for their own endpoints now: answer per path, the session
    // everywhere else (the old all-paths session stub painted broken homes).
    fetch: async (input) => {
      const path = new URL(String(input)).pathname
      if (path === "/api/page/home") return new Response(JSON.stringify({ stats: null, news: [], notices: [], agenda: [] }), { headers: { "content-type": "application/json" } })
      if (path === "/api/me/agenda") return new Response(JSON.stringify({ items: [] }), { headers: { "content-type": "application/json" } })
      return new Response(JSON.stringify({ user }), { headers: { "content-type": "application/json" } })
    },
    headers: { get: () => null },
  }
}

async function paint(url: string, user: unknown): Promise<string> {
  const out = await render(url, at(user))
  if (out.kind !== "page") throw new Error(`not a page: ${JSON.stringify(out.kind)}`)
  return out.html
}

// The masthead nav block only: the footer repeats 战队 and the brand repeats
// the home link, so anchors must be looked up where they mean something.
function navBlock(html: string): string {
  const block = html.match(/<nav class="c-nav[^"]*"[\s\S]*?<\/nav>/)
  if (!block) throw new Error("no masthead nav")
  return block[0]
}

function anchor(html: string, href: string, label: string): string {
  // Vue SSR 在插进来的文本两边放片段注释（<!--[-->首页<!--]-->），先剥掉再配
  const clean = html.replace(/<!--.*?-->/g, "")
  const found = [...clean.matchAll(new RegExp(`<a [^>]*href="${href}"[^>]*>${label}</a>`, "g"))].map((m) => m[0])
  if (found.length !== 1) throw new Error(`expected one ${href} ${label} anchor, got ${found.length}`)
  return found[0]
}

test("a visitor gets the masthead, the nav and the footer", async () => {
  const html = await paint("/", null)
  const nav = navBlock(html)
  for (const item of [
    ["首页", "/"],
    ["活动", "/tournaments/"],
    ["新闻", "/news/"],
    ["战队", "/teams/"],
    ["成员", "/members/"],
  ] as const) {
    const a = anchor(nav, item[1], item[0])
    // 在首页上，当前项是首页，其余都不是
    expect(a.includes('aria-current="page"')).toBe(item[1] === "/")
  }
  expect(nav).not.toContain('href="/scrims/"')
  expect(html).not.toContain('action="/search/"')
  expect(html).toContain('href="/accounts/login/"')
  expect(html).toContain('href="/accounts/signup/"')
  // 抽屉的「更多」对访客也画个人中心（照旧站），成员专属的是这些：
  expect(html).not.toContain("账号菜单")
  expect(html).not.toContain("我的报名")
  expect(html).not.toContain('href="/accounts/logout/"')
  expect(html).toContain('class="c-footer"')
  expect(html).toContain('href="https://github.com/Uniseem/sjtu-ow"')
  // 372: bottom disclaimer/copyright strip removed; HarmonyOS Sans notice moved to /about/.
  expect(html).not.toContain("c-footer__legal")
  expect(html).not.toContain("不是上海交通大学官方网站")
  expect(html).not.toContain("游戏图片版权归暴雪娱乐所有")
  expect(html).not.toContain("c-footer__statement")
  expect(html).not.toContain("c-footer__base")
  const out = await render("/", at(null))
  if (out.kind !== "page") throw new Error("expected page")
  expect(out.head).toContain('href="/assets/ow/crest-favicon.svg"')
  expect(out.head).toContain('href="/assets/ow/crest-icon-64.png"')
  expect(out.head).toContain('href="/assets/ow/crest-favicon.ico"')
  expect(out.head).toContain('href="/assets/ow/crest-apple-180.png"')
})

test("the current nav item follows the start of the path", async () => {
  const nav = navBlock(await paint("/teams/", null))
  expect(anchor(nav, "/teams/", "战队")).toContain('aria-current="page"')
  expect(anchor(nav, "/", "首页")).not.toContain("aria-current")
  expect(sectionOf("/registrations/3/")).toBe("tournaments")
  expect(sectionOf("/me/teams/")).toBe(null)
  expect(sectionOf("/news/文章/")).toBe("news")
  expect(sectionOf("/scrims/")).toBe("tournaments")
})

test("a member sees their own account area and footer column", async () => {
  const html = await paint("/", { nickname: "夜蛾", admin: false })
  expect(html).toContain("夜蛾")
  expect(html).toContain('href="/me/"')
  expect(html).toContain('href="/me/registrations/"')
  expect(html).not.toContain('href="/me/teams/"')
  expect(html).toContain('href="/accounts/logout/"')
  expect(html).not.toContain("管理后台")
  // The account menu never offers signup; the hero's 加入社区 stays on the
  // home page for everyone, as the old home template drew it unconditionally.
  const menu = html.match(/<div class="c-menu__panel">[\s\S]*?<\/div>\s*<\/details>/)
  expect(menu?.[0] ?? "").toContain('href="/accounts/logout/"')
  expect(menu?.[0] ?? "").not.toContain('href="/accounts/signup/"')
})

test("an admin also gets the back office link", async () => {
  const html = await paint("/", { nickname: "站长", admin: true, superuser: true, caps: [] })
  expect(html).toContain('href="/admin/"')
})

test("ordinary members do not get a management menu", async () => {
  const html = await paint("/", { nickname: "成员", admin: true, superuser: false, caps: ["admin.enter", "articles.publish_own", "images.contribute"] })
  expect(html).not.toContain('href="/submit/"')
  expect(html).not.toContain("管理后台")
})

test("a session without a nickname counts as a visitor", async () => {
  const html = await paint("/", { id: 7 })
  expect(html).not.toContain("账号菜单")
  expect(html).toContain('href="/accounts/login/"')
})

test("no colour-mode menu on the front site; the WeChat banner is painted hidden", async () => {
  const html = await paint("/", null)
  // 325: the stages carry light and dark; the masthead has no mode switch.
  expect(html).not.toContain("c-theme")
  expect(html).not.toContain("跟随系统")
  expect(html).toMatch(/class="c-banner c-banner--hint"[^>]*hidden/)
})

test("the built assets replace the source entry", () => {
  // Vite 真实写出的形状：入口键是 index.html（entry-client 并进同一个块）
  const manifest = {
    "index.html": { file: "assets/entry-a1.js", css: ["assets/entry-a1.css"], imports: ["_vue-9.js"], isEntry: true },
    "_vue-9.js": { file: "assets/vue-9.js", css: ["assets/vue-9.css"] },
  }
  const assets: Assets = assetsFromManifest(manifest)
  expect(assets).toEqual({
    entry: "/assets/entry-a1.js",
    css: ["/assets/entry-a1.css", "/assets/vue-9.css"],
    preloads: ["/assets/vue-9.js"],
  })
  // 源码模块作入口键时也一样认
  const bySource = assetsFromManifest({
    "src/entry-client.ts": { file: "assets/entry-b2.js" },
  })
  expect(bySource?.entry).toBe("/assets/entry-b2.js")
  const out = documentHTML({ head: "", html: "", state: { data: null, viewer: { user: null } }, assets })
  expect(out).toContain('<script type="module" src="/assets/entry-a1.js">')
  expect(out).toContain('<link rel="stylesheet" href="/assets/entry-a1.css">')
  expect(out).toContain('<link rel="modulepreload" href="/assets/vue-9.js">')
  expect(out).not.toContain("/src/entry-client.ts")
  // 开发态（没有清单）：仍指源码入口，交给 Vite 的中间件
  const dev = documentHTML({ head: "", html: "", state: { data: null, viewer: { user: null } }, assets: null })
  expect(dev).toContain('src="/src/entry-client.ts"')
  // 错误页（state null）：有样式和前台色板标记，但没有数据块和入口脚本（325 起前台不加载 theme.js）
  const bare = documentHTML({ head: "", html: "<main></main>", state: null, assets })
  expect(bare).toContain('<link rel="stylesheet" href="/assets/entry-a1.css">')
  expect(bare).toContain('class="ow-front" data-theme="light"')
  expect(bare).not.toContain('src="/theme.js"')
  expect(bare).not.toContain('type="module"')
  expect(bare).not.toContain('id="ow-state"')
  expect(bare).not.toContain("c-nojs")
})

test("avatar initials skip symbols and emoji", () => {
  expect(initial("夜蛾")).toBe("夜")
  expect(initial("· 小翼")).toBe("小")
  expect(initial("wyrm")).toBe("W")
  expect(initial("🌫️")).toBe("?")
  expect(initial("")).toBe("?")
})

test("every icon this round has its paths", () => {
  for (const name of [
    "search",
    "menu",
    "close",
    "chevron-down",
    "sun",
    "moon",
    "monitor",
    "info",
    "check-circle",
    "x-circle",
    "alert",
  ]) {
    expect(ICONS[name]?.length, name).toBeGreaterThan(0)
    for (const path of ICONS[name] ?? []) expect(path).toMatch(/^M/)
  }
})

test("SSR adds only asset dependencies of rendered modules", () => {
  const assets = { entry: "/assets/entry.js", css: ["/assets/base.css"], preloads: ["/assets/vue.js"] }
  expect(assetsForPage(assets, new Set(["page"]), {
    page: ["/assets/entry.js", "/assets/vue.js", "/assets/page.js", "/assets/page.css", "/assets/icon.svg"],
    other: ["/assets/other.js"],
  })).toEqual({ entry: assets.entry, css: ["/assets/base.css", "/assets/page.css"], preloads: ["/assets/vue.js", "/assets/page.js"] })
})

test("expandSSRManifest folds ?vue query keys and transitive client imports, and documentHTML preloads scripts before stylesheets (366)", () => {
  const clientManifest = {
    "index.html": { file: "assets/entry.js", isEntry: true, css: ["assets/index.css"] },
    "src/pages/Home.vue": { file: "assets/Home.js", imports: ["index.html", "_CPagehead.js"] },
    "_CPagehead.js": { file: "assets/CPagehead.js", imports: ["_CHeroVideo.js"], css: ["assets/head.css"] },
    "_CHeroVideo.js": { file: "assets/CHeroVideo.js" },
  }
  const ssrManifest = {
    "src/pages/Home.vue": ["/assets/Home.js"],
    "../../packages/ui/src/CPagehead.vue?vue&type=script&setup=true&lang.ts": ["/assets/CPagehead.js"],
  }
  const expanded = expandSSRManifest(ssrManifest, clientManifest)
  expect(expanded["../../packages/ui/src/CPagehead.vue"]).toContain("/assets/CPagehead.js")
  expect(expanded["../../packages/ui/src/CPagehead.vue"]).toContain("/assets/CHeroVideo.js")
  const baseAssets = assetsFromManifest(clientManifest)
  const pageAssets = assetsForPage(baseAssets, new Set(["src/pages/Home.vue", "../../packages/ui/src/CPagehead.vue"]), expanded)
  expect(pageAssets?.preloads).toEqual(["/assets/Home.js", "/assets/CPagehead.js", "/assets/CHeroVideo.js"])
  expect(pageAssets?.css).toEqual(["/assets/index.css", "/assets/head.css"])

  const doc = documentHTML({ head: "", html: "<main></main>", state: { data: null }, assets: pageAssets })
  const entryPreloadAt = doc.indexOf('<link rel="modulepreload" href="/assets/entry.js">')
  const childPreloadAt = doc.indexOf('<link rel="modulepreload" href="/assets/CHeroVideo.js">')
  const cssAt = doc.indexOf('<link rel="stylesheet" href="/assets/index.css">')
  expect(entryPreloadAt).toBeGreaterThan(0)
  expect(childPreloadAt).toBeGreaterThan(entryPreloadAt)
  expect(cssAt).toBeGreaterThan(childPreloadAt)
})
