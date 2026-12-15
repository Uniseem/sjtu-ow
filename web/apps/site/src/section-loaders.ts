import {
  getApiMembers, getApiPageHome, getApiPageNews, getApiTeams, getApiTournaments,
  type GetApiPageHomeOut, type GetApiPageNewsOut as NewsList,
} from "@sjtu-ow/api"
import type { LoadCtx } from "./router"

export async function loadHome(ctx: LoadCtx) {
  const home: GetApiPageHomeOut = await getApiPageHome(ctx.api)
  const agenda = home.agenda ?? []
  return { title: "首页", marker: "<", home, agenda }
}

export async function loadTeams(ctx: LoadCtx) {
  const data = await getApiTeams(ctx.api)
  return { title: "战队", teams: data.teams ?? [] }
}

// 334: no position filter on the page any more (the user); an old
// /members/?role=… link shows everyone.
export async function loadMembers(ctx: LoadCtx) {
  const roster = await getApiMembers(ctx.api)
  return { title: "成员", roster }
}

export async function loadNews(ctx: LoadCtx) {
  const category = (ctx.query.category ?? "").trim()
  const rawPage = (ctx.query.page ?? "").trim()
  const numeric = /^[-+]?\d+$/.test(rawPage) ? Number(rawPage) : 1
  const page = Number.isSafeInteger(numeric) ? (numeric === 0 ? -1 : numeric) : Number.MAX_SAFE_INTEGER
  const data: NewsList = await getApiPageNews(ctx.api, { category: category || undefined, page })
  return {
    title: data.title || "新闻",
    description: data.search_description,
    data,
    category,
    page: data.page,
  }
}

export async function loadEvents(ctx: LoadCtx) {
  const tournaments = await getApiTournaments(ctx.api)
  return { title: "活动", tournaments }
}
