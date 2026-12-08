<script setup lang="ts">
import { useRoute } from "vue-router"
import { getApiAdminScrimsIdBoard, getApiAdminTournamentsIdBoard } from "@sjtu-ow/api"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import CRoleIcon from "@sjtu-ow/ui/CRoleIcon.vue"
import AdminPage from "../../components/AdminPage.vue"
import ResourceState from "../../components/management/ResourceState.vue"
import { useAdminApi } from "../../core/api"
import { useResource } from "../management/use-resource"
import { activityHref, numericId, type ActivityKind } from "./domain"

const props = defineProps<{ kind: ActivityKind }>()
const api = useAdminApi()
const route = useRoute()
const id = numericId(route.params.id)
const resource = useResource(() => id, async (signal) => {
  if (props.kind === "scrims") {
    const board = await getApiAdminScrimsIdBoard(api, id, { order: "created" }, { signal })
    return { title: board.scrim?.title, signups: board.signups }
  }
  const board = await getApiAdminTournamentsIdBoard(api, id, { signal })
  return { title: board.tournament?.title, signups: board.entries }
})
</script>

<template>
  <AdminPage title="报名名单" section="activities" :back-href="activityHref(kind, id)" :back-label="resource.data.value?.title || '返回赛事'">
    <ResourceState :pending="resource.pending.value" :message="resource.message.value" :status="resource.status.value" @retry="resource.refresh" />
    <template v-if="resource.data.value">
      <table v-if="resource.data.value.signups.length" class="c-table c-table--stack">
        <caption class="sr-only">{{ resource.data.value.title }} · {{ resource.data.value.signups.length }} 人</caption>
        <thead><tr><th scope="col">昵称</th><th scope="col">游戏 ID</th><th scope="col">位置</th></tr></thead>
        <tbody>
          <tr v-for="signup in resource.data.value.signups" :key="signup.signup_id">
            <td class="font-semibold">{{ signup.nickname }}</td>
            <td data-label="游戏 ID" class="font-code">{{ signup.battletag || '已删除' }}</td>
            <td data-label="位置"><CRoleIcon :tank="signup.roles.includes('tank')" :damage="signup.roles.includes('damage')" :support="signup.roles.includes('support')" /></td>
          </tr>
        </tbody>
      </table>
      <CEmpty v-else title="还没有人报名" />
    </template>
  </AdminPage>
</template>
