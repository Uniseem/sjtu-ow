import type { RouteRecordRaw } from "vue-router"

export const managementRoutes: RouteRecordRaw[] = [
  { path: "/admin/", component: () => import("./Home.vue"), meta: { auth: "admin", title: "首页" } },
  { path: "/admin/users/", component: () => import("./Users.vue"), meta: { auth: "admin", title: "用户" } },
  { path: "/admin/users/:id(\\d{1,18})/", component: () => import("./UserDetail.vue"), meta: { auth: "admin", title: "用户" } },
  { path: "/admin/roles/", component: () => import("./Roles.vue"), meta: { auth: "admin", title: "角色" } },
  { path: "/admin/member-groups/", component: () => import("./Groups.vue"), meta: { auth: "admin", title: "成员分组" } },
  { path: "/admin/member-groups/new/", component: () => import("./GroupNew.vue"), meta: { auth: "admin", title: "新建分组", cap: "member_groups.manage" } },
  { path: "/admin/member-groups/:id(\\d{1,18})/", component: () => import("./GroupDetail.vue"), meta: { auth: "admin", title: "成员分组" } },
  { path: "/admin/settings/site/", alias: "/admin/settings/", component: () => import("./Settings.vue"), meta: { auth: "admin", title: "全站设置" } },
]
