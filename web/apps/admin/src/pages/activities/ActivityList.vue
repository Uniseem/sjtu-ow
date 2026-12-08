<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, shallowRef } from "vue"
import { useRoute, useRouter } from "vue-router"
import { ApiError, getApiAdminScrims, getApiAdminTournaments } from "@sjtu-ow/api"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import { useAdminApi } from "../../core/api"
import { useAdminSession } from "../../core/session"
import { showReadError } from "../../core/read-error"
import AdminPage from "../../components/AdminPage.vue"
import AdminNotice from "../../components/AdminNotice.vue"
import ActivityPager from "../../components/activities/ActivityPager.vue"
import { actionHref, activityHref, notifyHref, queryText, statusLabel, statusOptions, timestamp, type ActivityKind } from "./domain"

type Row = {
  kind: ActivityKind
  id: number
  title: string
  description: string
  status: string
  start?: string | null
  deadline?: string | null
  listHref: string
  canCancel: boolean
  canDelete: boolean
}

const api = useAdminApi()
const can = useAdminSession().can
const route = useRoute()
const router = useRouter()
const events = shallowRef<Row[]>([])
const pending = ref(true)
const message = ref("")
const search = ref(queryText(route.query.q))
const status = ref(queryText(route.query.status))
const filtered = computed(() => {
  const query = queryText(route.query.q).trim().toLocaleLowerCase()
  const state = queryText(route.query.status)
  return events.value.filter((item) => (!query || `${item.title} ${item.description}`.toLocaleLowerCase().includes(query))
    && (!state || state === item.status))
})
const perPage = 30
const pageCount = computed(() => Math.max(1, Math.ceil(filtered.value.length / perPage)))
const page = computed(() => {
  const requested = Number(route.query.page)
  return Number.isSafeInteger(requested) && requested > 0 ? Math.min(requested, pageCount.value) : 1
})
const visible = computed(() => filtered.value.slice((page.value - 1) * perPage, page.value * perPage))
let request: AbortController | undefined

async function load(): Promise<void> {
  request?.abort()
  const controller = new AbortController()
  request = controller
  pending.value = true
  message.value = ""
  const options = { signal: controller.signal }
  try {
    if (!can("tournaments.manage") && !can("scrims.manage")) throw new ApiError(403, "forbidden", "没有权限")
    const [tournaments, scrims] = await Promise.all([
      can("tournaments.manage") ? getApiAdminTournaments(api, options) : null,
      can("scrims.manage") ? getApiAdminScrims(api, options) : null,
    ])
    if (controller.signal.aborted) return
    const rows: Row[] = (tournaments?.tournaments ?? []).map((item) => ({
      kind: "tournaments",
      id: item.id,
      title: item.title,
      description: item.summary,
      status: item.status,
      start: item.starts_at,
      deadline: item.registration_closes_at,
      listHref: item.registration_mode === "individual"
        ? `/admin/tournaments/${item.id}/signups/` : `/admin/registrations/?tournament=${item.id}`,
      canCancel: item.status !== "cancelled" && (item.status !== "draft" || !item.missing.length),
      canDelete: item.can_delete,
    }))
    for (const item of scrims?.scrims ?? []) {
      rows.push({
        kind: "scrims",
        id: item.id,
        title: item.title,
        description: (item as typeof item & { description_plain?: string }).description_plain ?? "",
        status: item.status,
        start: item.starts_at,
        deadline: item.signup_deadline,
        listHref: `/admin/scrims/${item.id}/signups/`,
        canCancel: item.status !== "cancelled" && (item.status !== "draft" || !item.missing.length),
        canDelete: item.can_delete,
      })
    }
    events.value = rows.sort((a, b) => (b.start ?? "").localeCompare(a.start ?? "") || b.id - a.id)
  } catch (error) {
    if (controller.signal.aborted) return
    showReadError(error)
    message.value = error instanceof Error ? error.message : "暂时无法加载，请稍后再试。"
  } finally {
    if (!controller.signal.aborted) pending.value = false
  }
}

function pageHref(number: number) {
  return { path: "/admin/tournaments/", query: { ...route.query, page: String(number) } }
}

function filter(): void {
  const q = Array.from(search.value.trim()).slice(0, 50).join("")
  void router.replace({ path: "/admin/tournaments/", query: { q: q || undefined, status: status.value || undefined } })
}

onMounted(load)
onUnmounted(() => request?.abort())
</script>

<template>
  <AdminPage title="赛事" section="activities">
    <template #actions>
      <RouterLink v-if="can('tournaments.manage')" class="c-btn c-btn--primary" to="/admin/tournaments/new/"><CIcon name="plus" />新建赛事</RouterLink>
    </template>
    <form class="b-filters" role="search" @submit.prevent="filter">
      <input v-model="search" class="c-input" type="search" name="q" :maxlength="50" placeholder="搜索赛事" aria-label="搜索赛事">
      <select v-model="status" class="c-input" name="status" aria-label="状态" @change="filter">
        <option v-for="option in statusOptions" :key="option.value" :value="option.value">{{ option.label }}</option>
      </select>
      <button class="c-btn c-btn--secondary" type="submit">搜索</button>
    </form>
    <p v-if="pending" role="status">正在加载…</p>
    <AdminNotice v-else-if="message" :message="message" kind="error" />
    <table v-else-if="visible.length" class="c-table c-table--stack">
      <thead><tr><th scope="col">赛事</th><th scope="col">状态</th><th scope="col">比赛时间</th><th scope="col">报名截止</th><th scope="col"><span class="sr-only">操作</span></th></tr></thead>
      <tbody>
        <tr v-for="item in visible" :key="item.kind + ':' + item.id">
          <td><RouterLink class="b-title" :to="activityHref(item.kind, item.id)">{{ item.title || '（未命名赛事）' }}</RouterLink></td>
          <td data-label="状态">{{ statusLabel(item.status) }}</td>
          <td data-label="比赛时间">{{ timestamp(item.start) }}</td>
          <td data-label="报名截止">{{ timestamp(item.deadline) }}</td>
          <td>
            <div class="b-rowacts">
              <RouterLink v-if="item.status !== 'draft'" class="c-btn c-btn--secondary c-btn--sm" :to="item.listHref">报名名单</RouterLink>
              <details class="b-more c-menu">
                <summary aria-label="更多操作">更多<CIcon name="chevron-down" class="size-4" /></summary>
                <div class="c-menu__panel">
                  <RouterLink :to="activityHref(item.kind, item.id)">编辑</RouterLink>
                  <RouterLink v-if="item.status === 'draft'" :to="actionHref(item.kind, item.id, 'publish')">发布</RouterLink>
                  <template v-if="item.status === 'published'">
                    <RouterLink :to="notifyHref(item.kind, item.id)">通知全体成员</RouterLink>
                    <RouterLink :to="notifyHref(item.kind, item.id, true)">通知报名者</RouterLink>
                    <RouterLink :to="actionHref(item.kind, item.id, 'finish')">标记为已结束</RouterLink>
                  </template>
                  <RouterLink :to="`/admin/${item.kind}/copy/${item.id}/`">复制</RouterLink>
                  <RouterLink v-if="item.canCancel" class="is-danger" :to="actionHref(item.kind, item.id, 'cancel')">取消赛事</RouterLink>
                  <RouterLink v-if="item.canDelete" class="is-danger" :to="actionHref(item.kind, item.id, 'delete')">删除</RouterLink>
                </div>
              </details>
            </div>
          </td>
        </tr>
      </tbody>
    </table>
    <CEmpty v-else title="没有符合条件的赛事" />
    <ActivityPager v-if="!pending && !message" :page="page" :pages="pageCount" :previous="pageHref(page - 1)" :next="pageHref(page + 1)" />
    <button v-if="message" type="button" class="c-btn c-btn--secondary" @click="load">重试</button>
  </AdminPage>
</template>
