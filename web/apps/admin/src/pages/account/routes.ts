import type { RouteRecordRaw } from "vue-router"

// 335: every signed-in person's own API keys (design-next 335–336).
export const accountRoutes: RouteRecordRaw[] = [
  { path: "/admin/api-keys/", component: () => import("./ApiKeys.vue"), meta: { auth: "admin", title: "API 密钥" } },
]
