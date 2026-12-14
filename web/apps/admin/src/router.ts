import { createRouter, createWebHistory, loadRouteLocation, type RouteRecordRaw } from "vue-router"
import type { AdminSession } from "./core/session"
import { ApiError } from "@sjtu-ow/api"
import { showReadError } from "./core/read-error"
import { contentRoutes } from "./pages/content/routes"
import { activitiesRoutes } from "./pages/activities/routes"
import { managementRoutes } from "./pages/management/routes"
import { accountRoutes } from "./pages/account/routes"

export const ADMIN_ROUTES: RouteRecordRaw[] = [
  ...contentRoutes,
  ...activitiesRoutes,
  ...managementRoutes,
  ...accountRoutes,
  { path: "/admin/:pathMatch(.*)*", component: () => import("./pages/NotFound.vue") },
]

export function createAdminRouter(session: AdminSession) {
  const router = createRouter({
    history: createWebHistory(),
    routes: ADMIN_ROUTES,
    scrollBehavior(to, from, saved) {
      if (saved) return saved
      if (to.hash) return { el: to.hash }
      return to.path === from.path ? undefined : { top: 0 }
    },
  })
  router.beforeEach(async (to) => {
    if (!session.ready.value) {
      void loadRouteLocation(to).catch(() => {})
      await session.refresh()
    }
    if (!session.user.value) {
      window.location.assign("/accounts/login/?next=" + encodeURIComponent(to.fullPath))
      return false
    }
    if (!session.can("admin.enter")) {
      showReadError(new ApiError(403, "forbidden", "没有权限"))
      return false
    }
    if ((to.meta.superuser && !session.user.value.superuser) || (typeof to.meta.cap === "string" && !session.can(to.meta.cap))) {
      showReadError(new ApiError(403, "forbidden", "没有权限"))
      return false
    }
    return true
  })
  return router
}
