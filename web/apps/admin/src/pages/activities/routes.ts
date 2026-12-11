import type { RouteRecordRaw } from "vue-router"
import type { ActivityAction } from "./domain"

const digits = ":id(\\d{1,18})"
const edit = () => import("./ActivityEdit.vue")
const list = () => import("./ActivityList.vue")
const confirm = () => import("./ActivityConfirm.vue")
const notice = () => import("./ActivityNotice.vue")

function actionRoute(action: ActivityAction): RouteRecordRaw {
  const path = action === "delete"
    ? `/admin/tournaments/delete/${digits}/`
    : action !== "cancel"
      ? `/admin/tournaments/${digits}/action/${action}/`
      : `/admin/tournaments/${digits}/${action}/`
  return {
    path,
    name: `admin-tournaments-${action}`,
    component: confirm,
    props: { action },
    meta: { section: "activities", tab: "tournaments" },
  }
}

export const activitiesRoutes: RouteRecordRaw[] = [
  { path: "/admin/tournaments/", name: "admin-tournaments", component: list, meta: { section: "activities" } },
  { path: "/admin/tournaments/new/", name: "admin-tournaments-new", component: edit, props: { mode: "new" }, meta: { section: "activities", tab: "tournaments" } },
  { path: `/admin/tournaments/edit/${digits}/`, name: "admin-tournaments-edit", component: edit, props: { mode: "edit" }, meta: { section: "activities", tab: "tournaments" } },
  { path: `/admin/tournaments/copy/${digits}/`, name: "admin-tournaments-copy", component: edit, props: { mode: "copy" }, meta: { section: "activities", tab: "tournaments" } },
  ...(["publish", "finish", "cancel", "delete"] as const).map(actionRoute),
  {
    path: `/admin/tournaments/${digits}/signups/`,
    name: "admin-tournaments-signups",
    component: () => import("./ActivitySignups.vue"),
    meta: { section: "activities", cap: "tournaments.manage" },
  },
  { path: `/admin/tournaments/${digits}/teams/`, redirect: (to) => `/admin/tournaments/${to.params.id}/signups/` },
  {
    path: `/admin/announce/tournament/${digits}/`,
    name: "admin-tournament-notice",
    component: notice,
    meta: { section: "activities", tab: "tournaments" },
  },
  { path: "/admin/scrims/", redirect: "/admin/tournaments/" },
  { path: "/admin/scrims/:pathMatch(.*)*", redirect: "/admin/tournaments/" },
]
