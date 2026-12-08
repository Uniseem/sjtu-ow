import {
  getApiMembers, getApiPageHome, getApiPageNews, getApiTeams, getApiScrims, getApiTournaments,
  type GetApiPageHomeOut, type GetApiPageNewsOut as NewsList,
} from "@sjtu-ow/api"
import { validTeamRole } from "./team-domain"
import type { LoadCtx } from "./router"

export async function loadHome(ctx: LoadCtx) {
  const home: GetApiPageHomeOut = await getApiPageHome(ctx.api)
  const agenda = home.agenda ?? []
  // marker 里的 < 走真渲染，确认状态脚本把 < 转义了。页面上不显示。
  return { title: "首页", marker: "<", home, agenda }
}

export async function loadTeams(ctx: LoadCtx) {
  const role = validTeamRole(ctx.query.role ?? "")
  const list = await getApiTeams(ctx.api, {
    recruiting: ctx.query.recruiting === "1",
    role: role || undefined,
  })
  return { title: "战队", list }
}

export async function loadMembers(ctx: LoadCtx) {
  const roster = await getApiMembers(ctx.api, { role: ctx.query.role || undefined, free: ctx.query.free === "1" })
  return { title: "成员", roster }
}

export async function loadNews(ctx: LoadCtx) {
  const category = (ctx.query.category ?? "").trim()
  const rawPage = (ctx.query.page ?? "").trim()
  const numeric = /^[-+]?\d+$/.test(rawPage) ? Number(rawPage) : 1
  const page = Number.isSafeInteger(numeric) ? (numeric === 0 ? -1 : numeric) : Number.MAX_SAFE_INTEGER
  const data: NewsList = await getApiPageNews(ctx.api, { category: category || undefined, page })
  return {
    title: data.title || "资讯",
    description: data.search_description,
    data,
    category,
    page: data.page,
  }
}

export async function loadEvents(ctx: LoadCtx) {
  const [tournaments, scrims] = await Promise.all([getApiTournaments(ctx.api), getApiScrims(ctx.api)])
  return { title: "赛事", tournaments, scrims }
}
