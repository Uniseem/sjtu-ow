import {createMemoryHistory,createRouter} from "vue-router"
import {ADMIN_ROUTES} from "../../admin/src/router"
import { expect, test } from "vitest"
import { createSiteRouter } from "./router"
import { NAV } from "./sections"

function match(url: string) {
  const router = createSiteRouter(true)
  return router.resolve(url)
}

test("the navigation targets are pages", () => {
  for (const item of NAV) {
    expect(match(item.to).matched.length, item.to).toBeGreaterThan(0)
  }
})

test("a numeric id matches and anything else does not", () => {
  expect(match("/members/12/").matched.length).toBeGreaterThan(0)
  expect(match("/members/abc/").matched.length).toBe(0)
  expect(match("/members/123456789012345678/").matched.length).toBeGreaterThan(0)
  expect(match("/members/1234567890123456789/").matched.length).toBe(0)
})

test("the listed front pages resolve", () => {
  for (const url of [
    "/news/",
    "/news/screens-guide/",
    "/news/加入我们/",
    "/about/",
    "/terms/",
    "/privacy/",
    "/me/",
    "/me/registrations/",
    "/me/delete/",
    "/members/",
    "/members/3/",
    "/tournaments/",
    "/tournaments/8/",
    "/tournaments/8/signup/",
    "/accounts/login/",
    "/accounts/signup/",
    "/accounts/password/reset/confirm/",
  ]) {
    expect(match(url).matched.length, url).toBeGreaterThan(0)
  }
})

test("admin pages resolve cleanly", () => {
  for (const url of [
    "/admin/",
    "/admin/articles/",
    "/admin/articles/new/",
    "/admin/articles/12/",
    "/admin/categories/",
    "/admin/pages/",
    "/admin/images/",
    "/admin/tournaments/",
    "/admin/tournaments/new/",
    "/admin/tournaments/edit/5/",
    "/admin/tournaments/5/signups/",
    "/admin/users/",
    "/admin/users/1/",
    "/admin/roles/",
    "/admin/member-groups/",
    "/admin/member-groups/new/",
    "/admin/member-groups/2/",
    "/admin/settings/",
    "/admin/settings/site/",
  ]) {
    expect(createRouter({history:createMemoryHistory(),routes:ADMIN_ROUTES}).resolve(url).matched.length,url).toBeGreaterThan(0)
  }
})


// 334: a new page starts at the top; back/forward return; #anchors land
// below the floating bar.
test("page changes scroll to the top, back returns, anchors clear the bar", async () => {
  const { scrollFor, createSiteRouter } = await import("./router")
  const at = (fullPath: string) => {
    const route = createSiteRouter(true).resolve(fullPath)
    return route as unknown as Parameters<typeof scrollFor>[0]
  }
  expect(scrollFor(at("/members/1/"), at("/members/"), null)).toEqual({ top: 0 })
  expect(scrollFor(at("/news/?category=notice"), at("/news/"), null)).toEqual({ top: 0 })
  expect(scrollFor(at("/members/"), at("/members/1/"), { left: 0, top: 1200 })).toEqual({ left: 0, top: 1200 })
  expect(scrollFor(at("/me/#game-accounts"), at("/"), null)).toEqual({ el: "#game-accounts", top: 96 })
})
