import { expect, test } from "vitest"
import { handle } from "../server"
import { createSiteRouter } from "./router"

// F4 content pages through the real SSR handler, with Go stubbed per path.
type Answer = { status?: number; body: unknown }
async function page(url: string, answers: Record<string, Answer>, user: unknown = null) {
  const asked: string[] = []
  const queries: string[] = []
  const result = await handle({ method: "GET", url, headers: { get: () => null } }, {
    apiBase: "http://api.test",
    fetch: async (input) => {
      const path = new URL(String(input)).pathname
      asked.push(path)
      if (path === "/api/page/news") queries.push(new URL(String(input)).search)
      if (path === "/api/session") return Response.json({ user })
      const answer = answers[path]
      if (!answer) return Response.json({ error: { code: "not_found", message: "页面不存在" } }, { status: 404 })
      return Response.json(answer.body, { status: answer.status ?? 200 })
    },
  })
  // Vue's SSR inserts fragment comments around v-for/v-if text (233): tests
  // that match prose read `plain`, comments stripped.
  return { ...result, asked, queries, plain: String(result.body).replace(/<!--.*?-->/g, "") }
}

const terms = {
  slug: "terms",
  title: "用户协议",
  body_html: "<p>生效日期：2026 年 10 月 5 日</p>",
  seo_title: "",
  search_description: "",
  // 20:15 in Shanghai on the 10th; 12:15 UTC.
  last_published_at: "2026-10-10T12:15:00Z",
}

test("an about page: three tabs with the current one marked, title, last update in Shanghai time, body", async () => {
  const { status, body } = await page("/terms/", { "/api/page/terms": { body: terms } })
  expect(status).toBe(200)
  expect(body).toContain("<title>用户协议 · SJTU-OW</title>")
  expect(body).toMatch(/<nav class="c-tabs" aria-label="关于本站">/)
  expect(body).toContain('<a href="/terms/" aria-current="page">用户协议</a>')
  expect(body).toContain('<a href="/about/">关于站点</a>')
  expect(body).toContain('<a href="/privacy/">隐私政策</a>')
  expect(body).toContain('<h1 class="c-article__title">用户协议</h1>')
  expect(body).toContain('最后更新 <time class="font-numeric" datetime="2026-10-10T20:15:00+08:00">2026.10.10</time>')
  expect(body).toContain('<div class="c-prose"><p>生效日期：2026 年 10 月 5 日</p></div>')
})

test("the SEO title and description win when the editor set them; no update line without a date", async () => {
  const { body } = await page("/about/", {
    "/api/page/about": { body: { ...terms, slug: "about", title: "关于站点", seo_title: "关于 SJTU-OW", search_description: "社团介绍", last_published_at: null } },
  })
  expect(body).toContain("<title>关于 SJTU-OW · SJTU-OW</title>")
  expect(body).toContain('<meta name="description" content="社团介绍">')
  expect(body).toContain('<a href="/about/" aria-current="page">关于站点</a>')
  expect(body).toContain('<h1 class="c-article__title">关于站点</h1>')
  expect(body).not.toContain("最后更新")
})

test("any other page under the home page is served at /<slug>/, and Go's 404 stays a 404", async () => {
  const found = await page("/join-us/", { "/api/page/join-us": { body: { ...terms, slug: "join-us", title: "加入我们" } } })
  expect(found.status).toBe(200)
  expect(found.body).toContain('<h1 class="c-article__title">加入我们</h1>')
  // None of the three tabs is current on another page.
  expect(found.body).not.toContain('aria-current="page">关于站点')
  const missing = await page("/no-such-page/", {})
  expect(missing.status).toBe(404)
  expect(missing.asked).toContain("/api/page/no-such-page")
})

test("a Unicode slug reaches Go encoded once", async () => {
  const { status, asked } = await page("/%E5%8A%A0%E5%85%A5/", { "/api/page/%E5%8A%A0%E5%85%A5": { body: { ...terms, title: "加入" } } })
  expect(asked).toContain("/api/page/%E5%8A%A0%E5%85%A5")
  expect(status).toBe(200)
})

test("addresses Wagtail never served as pages stay 404 without asking Go", async () => {
  for (const url of ["/wp-login.php/", "/a/b/", "/.env/"]) {
    const { status, asked } = await page(url, {})
    expect(status, url).toBe(404)
    expect(asked.filter((p) => p.startsWith("/api/page/")), url).toEqual([])
  }
})

test("fixed routes outrank the page slug", async () => {
  const router = createSiteRouter(true)
  for (const url of ["/news/", "/teams/", "/members/", "/me/", "/admin/"]) {
    expect(router.resolve(url).matched[0]?.path, url).not.toContain(":slug")
  }
  expect(router.resolve("/join-us/").matched[0]?.path).toContain(":slug")
})

const member = { id: 7, nickname: "成员", email: "m@example.com", admin: false, superuser: false, caps: [] as string[], email_verified: true, is_sjtu: true, can_comment: true }

// --- 275: the article page, the news list, the home page ----

const article = {
  id: 7,
  slug: "screens-guide",
  title: "截图指南",
  category_name: "攻略",
  category_slug: "guides",
  summary: "新人入门的截图方法。",
  body_html: "<p>先打开游戏。</p><h2 id='h-1'>第一步</h2><p>按截图键。</p>",
  char_count: 120,
  reading_time: 2,
  author_name: "小满",
  comments_enabled: true,
  first_published_at: "2026-10-10T12:00:00Z",
  headings: [{ level: 2, text: "第一步", id: "h-1" }],
}

const memberSession = { ...member, id: 5, nickname: "夜蛾" }

test("an article: cover head with the category link, facts and prose without comments", async () => {
  const { status, plain: body } = await page("/news/screens-guide/", { "/api/page/news/screens-guide": { body: article } })
  expect(status).toBe(200)
  expect(body).toContain("<title>截图指南 · SJTU-OW</title>")
  expect(body).toContain('<nav class="c-crumbs" aria-label="位置"><a href="/">首页</a>')
  expect(body).toContain('<a href="/news/?category=guides">攻略</a>')
  expect(body).toContain('<a href="/news/?category=guides" class="c-tag c-tag--accent">攻略</a>')
  expect(body).toContain("<h1 class=\"c-cover__title\">截图指南</h1>")
  expect(body).toContain("<p class=\"c-cover__summary\">新人入门的截图方法。</p>")
  expect(body).toContain('<span class="c-article__author">小满</span>')
  expect(body).toContain("约 <span class=\"font-numeric\">2</span> 分钟")
  expect(body).toContain("<span class=\"font-numeric\">120</span> 字")
  expect(body).toContain('<div class="c-prose"><p>先打开游戏。</p>')
  expect(body).not.toContain("c-toc")
  expect(body).not.toContain("发表评论")
  expect(body).not.toContain("<textarea")
})

test("the SEO title and description, and the update line only past a day", async () => {
  const { plain: body } = await page("/news/screens-guide/", {
    "/api/page/news/screens-guide": { body: { ...article, seo_title: "截图教学", search_description: "怎么截图", last_published_at: "2026-10-13T12:00:00Z" } },
  })
  expect(body).toContain("<title>截图教学 · SJTU-OW</title>")
  expect(body).toContain('<meta name="description" content="怎么截图">')
  expect(body).toContain("更新于 <time class=\"font-numeric\"")
  const fresh = await page("/news/screens-guide/", {
    "/api/page/news/screens-guide": { body: { ...article, last_published_at: "2026-10-10T15:00:00Z" } },
  })
  expect(fresh.plain).not.toContain("更新于")
})

test("the contents arrive at three headings, in a fold and a side nav", async () => {
  const headings = [
    { level: 2, text: "第一步", id: "h-1" },
    { level: 3, text: "第二步", id: "h-2" },
    { level: 2, text: "第三步", id: "h-3" },
  ]
  const { plain: body } = await page("/news/screens-guide/", { "/api/page/news/screens-guide": { body: { ...article, headings } } })
  expect(body).toContain('<details class="c-toc c-toc--fold">')
  expect(body).toContain('<nav class="c-toc c-toc--side" aria-label="目录">')
  expect(body).toContain('<li class="c-toc__item c-toc__item--h3"><a href="#h-2">第二步</a></li>')
})

test("Go's 404 for an unknown, unpublished or forbidden article stays a 404", async () => {
  const { status } = await page("/news/no-such/", {})
  expect(status).toBe(404)
})

test("the news list: tabs with the current one marked, the intro, cards, pager", async () => {
  const data = {
    total: 14, page: 2, page_size: 12,
    categories: [{ slug: "guides", name: "攻略" }, { slug: "notice", name: "公告" }],
    intro_html: "<p>社区的文章栏目。</p>",
    items: [{ id: 1, slug: "screens-guide", title: "截图指南", category_name: "攻略", summary: "新人入门的截图方法。", reading_time: 2, author_name: "小满", first_published_at: "2026-10-10T12:00:00Z", cover_image_id: 9, pinned: false }],
  }
  const { status, plain: body } = await page("/news/?category=guides&page=2", { "/api/page/news": { body: data } })
  expect(status).toBe(200)
  expect(body).toContain("<title>新闻 · SJTU-OW</title>")
  // 325: without a column banner the head is the plain night stage, the
  // category tabs under its title; no day/night scene any more.
  // 352: the head stays uncut while the foreground .c-curtain carries the seam.
  expect(body).toContain('<header class="c-pagehead c-pagehead--stage is-night">')
  expect(body).toContain('<div class="c-curtain">')
  expect(body).not.toContain("/static/img/placeholders/section-news")
  expect(body).not.toContain("c-pagehead__lede")
  expect(body).toContain('<a href="/news/" aria-current="undefined">全部</a>'.replace(" aria-current=\"undefined\"", ""))
  expect(body).toContain('<a href="/news/?category=guides" aria-current="page">攻略</a>')
  expect(body).toContain('<a href="/news/?category=notice">公告</a>')
  expect(body).not.toContain('href="/submit/"')
  expect(body).toContain("截图指南")
  expect(body).toContain('href="?category=guides&amp;page=1" rel="prev"')
  expect(body).toContain("<strong>2</strong> / 2</span>")
})

test("the news list without the column data (BE-5 pending) still lists; an empty category is the empty state", async () => {
  const bare = await page("/news/", { "/api/page/news": { body: { total: 0, page: 1, page_size: 12, items: [] } } })
  expect(bare.body).toContain('aria-current="page">全部</a>')
  expect(bare.body).not.toContain("c-pagehead__lede")
  expect(bare.body).toContain('<p class="c-empty__title">暂无文章</p>')
  expect(bare.body).not.toContain("这个分类还没有已发布的文章。")
  expect(bare.body).not.toContain("c-pager")
})

const EMPTY_HOME = { stats: null, news: [], notices: [], agenda: [] }

test("nullable home collections, news rows and heading nodes never become renderable items", async () => {
  const home = await page("/", { "/api/page/home": { body: { ...EMPTY_HOME, news: [null], notices: [null] } } })
  expect(home.status).toBe(200)
  const news = await page("/news/", { "/api/page/news": { body: { total: 1, page: 1, page_size: 12, items: [null, article], categories: [null, { slug: "guides", name: "攻略" }] } } })
  expect(news.status).toBe(200)
  expect(news.body).toContain("截图指南")
  const short = await page("/news/screens-guide/", { "/api/page/news/screens-guide": { body: { ...article, headings: [null, { id: "first", level: 2, text: "第一节" }, null, { id: "second", level: 2, text: "第二节" }] } } })
  expect(short.status).toBe(200)
  expect(short.body).not.toContain('class="c-toc ')
})

test("the home page: hero, figures, sections; a visitor has no agenda", async () => {
  const { status, plain: body } = await page("/", { "/api/page/home": { body: EMPTY_HOME } })
  expect(status).toBe(200)
  expect(body).toContain("<title>首页 · 上海交通大学守望先锋社区（上海交大守望先锋） · SJTU-OW</title>")
  expect(body).toContain('<h1 id="hero-title" class="c-hero__title"><span>上海交通大学</span><span>守望先锋社区</span></h1>')
  expect(body).toContain('<a href="/accounts/signup/" class="c-btn c-btn--primary">加入社区')
  expect(body).toContain("注册成员</dt><dd>0</dd>")
  expect(body).toContain("<dt>战队</dt><dd>0</dd>")
  expect(body).not.toContain("全部战队")
  expect(body).not.toContain("我的安排")
})

test("the home page paints the real blocks and the member's agenda", async () => {
  const home = {
    stats: { member_count: 41, activity_count: 128, team_count: 1, founded_on: "2020-10-25", age: { years: 6, days: 350 }, hero_image_id: null, qq_group_url: "https://qm.qq.com/x" },
    feature_tournament: { id: 3, title: "秋季活动", phase: "open", phase_label: "报名中", signup_count: 24, registration_closes_at: "2026-10-15T12:00:00Z", facts: "个人报名 · 报名截止 10.15 20:00 · 已报名 24 人" },
    news: [{ id: 1, slug: "screens-guide", title: "截图指南", category_name: "攻略", summary: "新人入门的截图方法。", reading_time: 2, author_name: "小满", first_published_at: "2026-10-10T12:00:00Z", pinned: true }],
    notices: [{ id: 2, slug: "site-open", title: "网站开放注册", month: "10", day: "11", published_at_raw: "2026-10-11T00:00:00Z" }],
    teams: [{ id: 1, slug: "sjtu-varsity", name: "SJTU 校队一队", badge: "校队主力", tagline: "", honors: [], roster: [{ id: 10, user_id: 5, name: "夜蛾", game_id: "", role: "tank", captain: true, heroes: ["温斯顿"], avatar_image_id: null, default_avatar_image_id: null, note: "" }] }],
  }
  const agenda = { items: [{ kind: "活动", title: "秋季活动", url: "/tournaments/3/", when: "2026-10-16T12:00:00Z", note: "已报名" }] }
  const { plain: body, asked } = await page("/", { "/api/page/home": { body: { ...home, agenda: agenda.items } } }, memberSession)
  expect(asked.filter((path) => path === "/api/page/home")).toHaveLength(1)
  expect(asked).not.toContain("/api/me/agenda")
  expect(body).toContain("<dt>注册成员</dt><dd>41</dd>")
  expect(body).toContain("6 年 350 天")
  expect(body).toContain('<a href="https://qm.qq.com/x" class="c-btn c-btn--secondary" rel="noopener" data-quick="qq">加入 QQ 群</a>')
  expect(body).toMatch(/<span class="(?=[^"]*\bc-feature__badge\b)(?=[^"]*\bc-plate--live\b)[^"]*">/)
  expect(body).toContain('报名中')
  expect(body).toContain("24 人")
  expect(body).not.toContain("c-feature__facts")
  expect(body).toContain("我的安排")
  expect(body).toContain('<a href="/tournaments/3/" class="c-stretch">秋季活动</a>')
  expect(body).not.toContain("活动 · 周五 20:00 · 已报名")
  expect(body).toContain('<span class="c-tag c-tag--accent">置顶</span>')
  expect(body).toContain('<a href="/teams/" class="c-btn c-btn--quiet">全部战队')
  expect(body).toContain("SJTU 校队一队</a>")
})

test("home uses Shanghai's two-digit calendar days in agenda, and undated agenda items show 时间未定", async () => {
  const home = {
    ...EMPTY_HOME,
    agenda: [{ kind: "活动", title: "月初活动", url: "/tournaments/1/", when: "2026-10-06T16:00:00Z", note: "已报名" }, { kind: "活动", title: "待定活动", url: "/tournaments/2/", when: null, note: "已报名" }],
  }
  const { plain } = await page("/", { "/api/page/home": { body: home } }, memberSession)
  expect(plain.match(/<b>07<\/b>/g)).toHaveLength(1)
  expect(plain).toContain("<b>未定</b>")
})

test("news uses the published column heading and SEO, and the API's effective page", async () => {
  const { plain } = await page("/news/?page=999", { "/api/page/news": { body: { total: 13, page: 2, page_size: 12, title: "社区资讯", seo_title: "社区新闻", search_description: "栏目说明", intro_html: "", categories: [], items: [{ ...article, author: null }] } } })
  expect(plain).toContain("<title>社区新闻 · SJTU-OW</title>")
  expect(plain).toContain("社区资讯</h1>")
  expect(plain).toContain('<meta name="description" content="栏目说明">')
  expect(plain).toContain("<strong>2</strong> / 2")
})


test("news translates zero, negative and huge page numbers to the old paginator's last page", async () => {
  for (const [query, expected] of [["0", "-1"], ["-2", "-2"], ["99999999999999999999999999999", String(Number.MAX_SAFE_INTEGER)], ["garbage", "1"], ["1.5", "1"]]) {
    const result = await page(`/news/?page=${query}`, { "/api/page/news": { body: { total: 0, page: 1, page_size: 12, title: "News", categories: [], intro_html: "", items: [] } } })
    expect(new URLSearchParams(result.queries[0]).get("page")).toBe(expected)
  }
})

test("home's default cover uses the old drift class; an explicit cover stays still", async () => {
  const feature = { id: 3, title: "活动", phase: "open", phase_label: "报名中", signup_count: 0, default_cover_image_id: 20, facts: "个人报名" }
  const result = await page("/", { "/api/page/home": { body: { ...EMPTY_HOME, feature_tournament: feature } } })
  const fallback = result.plain.match(/<img src="\/media\/r\/20\/fill-1280x720\.webp" class="([^"]+)"/)
  expect(fallback?.[1].split(" ").sort()).toEqual(["c-feature__img", "c-drift", "c-drift--4"].sort())
  const explicit = await page("/", { "/api/page/home": { body: { ...EMPTY_HOME, feature_tournament: { ...feature, cover_image_id: 30 } } } })
  expect(explicit.plain).toContain('src="/media/r/30/fill-1280x720.webp" class="c-feature__img"')
})


test("a draft or restricted public page stays 404 for a signed-in author", async () => {
  const result=await page("/news/screens-guide/", {"/api/page/news/screens-guide": {status:404,body:{error:{code:"not_found",message:"Article unavailable"}}}},memberSession)
  expect(result.status).toBe(404)
})

test("article detail and standard reading pages render the back-to-top floating control while list/home pages do not (363)", async () => {
  const artRes = await page("/news/screens-guide/", { "/api/page/news/screens-guide": { body: article } })
  expect(artRes.status).toBe(200)
  expect(artRes.body).toContain("data-back-to-top")
  expect(artRes.body).toContain('aria-label="回到顶部"')
  expect(artRes.body).not.toMatch(/\sstyle=/)

  const stdRes = await page("/terms/", { "/api/page/terms": { body: terms } })
  expect(stdRes.status).toBe(200)
  expect(stdRes.body).toContain("data-back-to-top")

  const homeRes = await page("/", { "/api/page/home": { body: EMPTY_HOME } })
  expect(homeRes.body).not.toContain("data-back-to-top")
})
