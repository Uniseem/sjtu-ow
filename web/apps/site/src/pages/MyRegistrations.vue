<script lang="ts">
import type { LoadCtx } from "../router"
import { httpError } from "../router"
import { getApiMeRegistrations } from "@sjtu-ow/api"
import { personalRegistrations } from "../personal-list-schema"

export async function load(ctx: LoadCtx) {
  const viewer = await ctx.viewer()
  if (!viewer.user) throw httpError(401)
  const registrations = await getApiMeRegistrations(ctx.api)
  return { title: "我的活动报名", user: viewer.user, registrations: personalRegistrations(registrations) }
}
</script>

<script setup lang="ts">
import { inject, reactive, ref, watch } from "vue"
import { useHead } from "@unhead/vue"
import { deleteApiTournamentsIdSignup } from "@sjtu-ow/api"
import { useConfirm } from "@sjtu-ow/shared/confirm"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import CStatus from "@sjtu-ow/ui/CStatus.vue"
import CRoleIcon from "@sjtu-ow/ui/CRoleIcon.vue"
import CMutationError from "@sjtu-ow/ui/CMutationError.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import PersonalSessionLayout from "../components/PersonalSessionLayout.vue"
import PersonalCalendar from "../components/PersonalCalendar.vue"
import { requirePageData } from "../personal"
import type { ViewerUser } from "../viewer"
import { signupStatus, type PersonalRegistrations } from "../registration-display"
import { useApi } from "../api"
import { useMutation } from "../use-mutation"

const data = requirePageData(inject<{ user: ViewerUser; registrations: PersonalRegistrations }>("page-data"))
const registrations = reactive({ ...data.registrations })
const api = useApi()
const confirm = useConfirm()
const cancellingId = ref<number | null>(null)
const notice = ref("")
const cancel = useMutation(
  (id: number, extras) => deleteApiTournamentsIdSignup(api, id, extras),
  () => {
    registrations.individual_signups = registrations.individual_signups?.filter((signup) => signup.tournament_id !== cancellingId.value)
    notice.value = "活动报名已取消。"
  },
)

function cancelSignup(id: number): void {
  if (!cancel.canStart.value || !confirm("取消这项活动的报名？")) return
  cancellingId.value = id
  notice.value = ""
  void cancel.submit(id)
}

watch(() => data.registrations, (next) => { Object.assign(registrations, next) })
useHead({ title: "我的活动报名 · SJTU-OW", meta: [{ name: "robots", content: "noindex" }] })
</script>

<template>
  <PersonalSessionLayout title="我的活动报名" current="/me/registrations/" :user="data.user">
    <p v-if="notice" class="text-sm text-fg-2" role="status">{{ notice }}</p>
    <section v-if="registrations.individual_signups?.length" aria-labelledby="me-individual">
      <SectionHead title="已报名活动" heading-id="me-individual" />
      <table class="c-table c-table--stack">
        <thead>
          <tr><th scope="col">活动</th><th scope="col">活动时间</th><th scope="col">游戏 ID</th><th scope="col">位置</th><th scope="col">状态</th><th scope="col" class="is-num">操作</th></tr>
        </thead>
        <tbody>
          <tr v-for="signup in registrations.individual_signups" :key="signup.id">
            <td data-label="活动"><a :href="'/tournaments/' + signup.tournament_id + '/'" class="font-semibold hover:text-primary-text">{{ signup.title }}</a></td>
            <td data-label="活动时间" class="font-numeric" data-starts>{{ signup.starts_label }}</td>
            <td data-label="游戏 ID" class="font-code">{{ signup.battletag ?? '游戏 ID 已删除' }}</td>
            <td data-label="位置"><CRoleIcon :tank="signup.role_tank" :damage="signup.role_damage" :support="signup.role_support" /></td>
            <td data-label="状态"><CStatus :kind="signupStatus(signup).kind" :label="signupStatus(signup).label" /></td>
            <td data-label="操作" class="is-num">
              <form v-if="signup.registration_open" method="post" :action="'/tournaments/' + signup.tournament_id + '/signup/cancel/'" class="inline-block" @submit.prevent="cancelSignup(signup.tournament_id)">
                <button type="submit" class="c-btn c-btn--danger c-btn--sm" :disabled="!cancel.canStart.value">取消报名</button>
              </form>
            </td>
          </tr>
        </tbody>
      </table>
      <CMutationError :message="cancel.message.value" :uncertain="cancel.uncertain.value" :pending="cancel.pending.value" @retry="cancel.retry" />
    </section>
    <CEmpty v-else title="还没有报名活动" action-url="/tournaments/" action-label="查看活动" />
    <PersonalCalendar v-if="registrations.calendar" :calendar="registrations.calendar" />
  </PersonalSessionLayout>
</template>
