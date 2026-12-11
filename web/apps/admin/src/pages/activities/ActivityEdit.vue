<script setup lang="ts">
import { showReadError } from "../../core/read-error"
import { computed, onMounted, onUnmounted, shallowRef, watch } from "vue"
import { useRoute } from "vue-router"
import { ApiError, getApiAdminTournamentsId } from "@sjtu-ow/api"
import type { GetApiAdminTournamentsIdOut } from "@sjtu-ow/api"
import { useAdminApi } from "../../core/api"
import AdminPage from "../../components/AdminPage.vue"
import AdminNotice from "../../components/AdminNotice.vue"
import TournamentEditor from "../../components/activities/TournamentEditor.vue"
import { activityHref, numericId } from "./domain"
import { getTournamentCopyPreview, getTournamentDefaults, type TournamentDefaults } from "./pending"

const props = defineProps<{ mode: "new" | "edit" | "copy" }>()
const api = useAdminApi()
const route = useRoute()
const tournamentDefaults = shallowRef<TournamentDefaults | undefined>(undefined)
const tournament = shallowRef<GetApiAdminTournamentsIdOut | null>(null)
const pending = shallowRef(true)
const error = shallowRef("")
const title = computed(() => {
  const name = tournament.value?.tournament?.title ?? ""
  if (props.mode === "new") return "新建活动"
  if (props.mode === "copy") return `复制活动：${name}`
  return name || "（未命名活动）"
})
let request: AbortController | null = null
let sequence = 0

async function load(): Promise<void> {
  request?.abort()
  request = new AbortController()
  const token = ++sequence
  pending.value = true
  error.value = ""
  tournament.value = null
  const id = numericId(route.params.id)
  try {
    if (props.mode === "new") {
      const defaults = await getTournamentDefaults(api, { signal: request.signal })
      if (sequence === token) tournamentDefaults.value = defaults
      return
    }
    if (!id) throw new ApiError(404, "not_found", "找不到这个页面")
    const value = props.mode === "copy"
      ? await getTournamentCopyPreview(api, id, { signal: request.signal })
      : await getApiAdminTournamentsId(api, id, { signal: request.signal })
    if (sequence !== token) return
    if (!value.tournament) throw new ApiError(404, "not_found", "找不到这个页面")
    tournament.value = value
  } catch (failure) {
    if (sequence !== token || request.signal.aborted) return
    showReadError(failure)
    error.value = failure instanceof Error ? failure.message : "暂时无法打开，请稍后再试。"
  } finally {
    if (sequence === token) pending.value = false
  }
}

onMounted(load)
watch(() => [route.params.id, props.mode], load)
onUnmounted(() => { sequence += 1; request?.abort() })
</script>

<template>
  <AdminPage :title="title" section="activities" :back-href="activityHref()">
    <p v-if="pending" role="status">正在加载…</p>
    <AdminNotice v-else-if="error" :message="error" kind="error" />
    <TournamentEditor
      v-else
      :key="`${mode}-${route.params.id ?? 'new'}`"
      :detail="tournament"
      :defaults="tournamentDefaults"
      :mode="mode"
    />
    <button v-if="error" type="button" class="c-btn c-btn--secondary" @click="load">重试</button>
  </AdminPage>
</template>
