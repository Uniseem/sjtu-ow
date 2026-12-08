import type { RouteRecordRaw } from "vue-router"
import type { ActivityAction, ActivityKind } from "./domain"

const digits = ":id(\\d{1,18})"
const edit = () => import("./ActivityEdit.vue")
const list = () => import("./ActivityList.vue")
const confirm = () => import("./ActivityConfirm.vue")
const notice = () => import("./ActivityNotice.vue")

function actionRoute(kind: ActivityKind, action: ActivityAction): RouteRecordRaw {
  const path = action === "delete"
    ? `/admin/${kind}/delete/${digits}/`
    : kind === "tournaments" && action !== "cancel"
      ? `/admin/${kind}/${digits}/action/${action}/`
      : `/admin/${kind}/${digits}/${action}/`
  return {
    path,
    name: `admin-${kind}-${action}`,
    component: confirm,
    props: { kind, action },
    meta: { section: "activities", tab: kind },
  }
}

function activityRoutes(kind: ActivityKind): RouteRecordRaw[] {
  return [
    {
      path: `/admin/${kind}/new/`,
      name: `admin-${kind}-new`,
      component: edit,
      props: { kind, mode: "new" },
      meta: { section: "activities", tab: kind },
    },
    {
      path: `/admin/${kind}/edit/${digits}/`,
      name: `admin-${kind}-edit`,
      component: edit,
      props: { kind, mode: "edit" },
      meta: { section: "activities", tab: kind },
    },
    {
      path: `/admin/${kind}/copy/${digits}/`,
      name: `admin-${kind}-copy`,
      component: edit,
      props: { kind, mode: "copy" },
      meta: { section: "activities", tab: kind },
    },
    ...(["publish", "finish", "cancel", "delete"] as const).map((action) => actionRoute(kind, action)),
  ]
}

export const activitiesRoutes: RouteRecordRaw[] = [
  { path: "/admin/tournaments/", name: "admin-tournaments", component: list, meta: { section: "activities" } },
  { path: "/admin/scrims/", redirect: "/admin/tournaments/" },
  ...activityRoutes("tournaments"),
  ...activityRoutes("scrims").filter((route) => route.name !== "admin-scrims-new"),
  { path: "/admin/scrims/new/", redirect: "/admin/tournaments/new/" },
  ...(["tournaments", "scrims"] as const).map((kind) => ({
    path: `/admin/${kind}/${digits}/signups/`,
    name: `admin-${kind}-signups`,
    component: () => import("./ActivitySignups.vue"),
    props: { kind },
    meta: { section: "activities", cap: kind + ".manage" },
  })),
  { path: `/admin/tournaments/${digits}/teams/`, redirect: (to) => `/admin/tournaments/${to.params.id}/signups/` },
  { path: `/admin/scrims/${digits}/split/`, redirect: (to) => `/admin/scrims/${to.params.id}/signups/` },
  { path: `/admin/scrims/${digits}/split/text/`, redirect: (to) => `/admin/scrims/${to.params.id}/signups/` },
  {
    path: `/admin/announce/tournament/${digits}/`,
    name: "admin-tournament-notice",
    component: notice,
    props: { kind: "tournaments" },
    meta: { section: "activities", tab: "tournaments" },
  },
  {
    path: `/admin/announce/scrim/${digits}/`,
    name: "admin-scrim-notice",
    component: notice,
    props: { kind: "scrims" },
    meta: { section: "activities", tab: "scrims" },
  },
]
