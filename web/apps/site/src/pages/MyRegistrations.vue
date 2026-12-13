<script lang="ts">
import type { LoadCtx } from "../router"
import { httpError } from "../router"
import { getApiMeRegistrations } from "@sjtu-ow/api"
import { personalRegistrations } from "../personal-list-schema"

export async function load(ctx: LoadCtx) {
  const viewer = await ctx.viewer()
  if (!viewer.user) throw httpError(401)
  const registrations = await getApiMeRegistrations(ctx.api)
  return {
    title: "我的报名与账号",
    user: viewer.user,
    social: viewer.site?.social_login === true,
    registrations: personalRegistrations(registrations),
  }
}
</script>

<script setup lang="ts">
import { inject, reactive, ref, watch } from "vue"
import { useHead } from "@unhead/vue"
import { deleteApiTournamentsIdSignup, getApiMeExport, postApiAuthLogout } from "@sjtu-ow/api"
import { useConfirm } from "@sjtu-ow/shared/confirm"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CStatus from "@sjtu-ow/ui/CStatus.vue"
import CRoleIcon from "@sjtu-ow/ui/CRoleIcon.vue"
import CMutationError from "@sjtu-ow/ui/CMutationError.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import PersonalSessionLayout from "../components/PersonalSessionLayout.vue"
import { requirePageData } from "../personal"
import type { ViewerUser } from "../viewer"
import { signupStatus, type PersonalRegistrations } from "../registration-display"
import { useApi } from "../api"
import { useMutation } from "../use-mutation"
import { useAccountForm, finishAccountAction } from "../account-form"
import { downloadJSON } from "../upload"

const data = requirePageData(inject<{ user: ViewerUser; social?: boolean; registrations: PersonalRegistrations }>("page-data"))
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
const logout = useMutation(
  (_body: Record<string, never>, extras) => postApiAuthLogout(api, extras),
  () => finishAccountAction("/"),
)
const exporting = useAccountForm()

function cancelSignup(id: number): void {
  if (!cancel.canStart.value || !confirm("取消这项活动的报名？")) return
  cancellingId.value = id
  notice.value = ""
  void cancel.submit(id)
}

function exportAccount(): void {
  void exporting.submit(async () => {
    const result = await getApiMeExport(api, { unauthorized: "throw" })
    downloadJSON(result, "sjtu-ow-personal-information.json")
  })
}

watch(() => data.registrations, (next) => { Object.assign(registrations, next) })
useHead({ title: "我的报名与账号 · SJTU-OW", meta: [{ name: "robots", content: "noindex" }] })
</script>

<template>
  <PersonalSessionLayout title="我的报名与账号" current="/me/registrations/" :user="data.user">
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

    <section id="account" class="scroll-mt-24" aria-labelledby="me-account">
      <SectionHead title="账号与安全" heading-id="me-account" />
      <ul class="c-rows max-w-3xl">
        <li v-if="!data.social" class="c-row c-row--plain">
          <div class="c-row__main">
            <h3 class="c-row__title">密码</h3>
          </div>
          <a href="/accounts/password/change/" class="c-btn c-btn--secondary">修改密码</a>
        </li>
        <li class="c-row c-row--plain">
          <div class="c-row__main">
            <h3 class="c-row__title">邮箱</h3>
            <p class="c-row__text">{{ data.social ? "用于接收网站通知。" : "用于登录和接收验证码，只有你自己和超级管理员能看到。" }}</p>
          </div>
          <a href="/accounts/email/" class="c-btn c-btn--secondary">修改邮箱</a>
        </li>
        <li class="c-row c-row--plain">
          <div class="c-row__main">
            <h3 class="c-row__title">退出登录</h3>
          </div>
          <form method="post" action="/accounts/logout/" @submit.prevent="logout.submit({})">
            <button type="submit" class="c-btn c-btn--secondary" :disabled="!logout.canStart.value">退出登录</button>
          </form>
        </li>
        <li class="c-row c-row--plain">
          <div class="c-row__main">
            <h3 class="c-row__title">导出个人数据（JSON）</h3>
          </div>
          <a href="/me/export/" class="c-btn c-btn--secondary" data-no-loading :aria-disabled="exporting.pending.value || undefined" @click.prevent="exportAccount">
            <CIcon name="download" />导出我的个人信息
          </a>
        </li>
        <li class="c-row c-row--plain">
          <div class="c-row__main">
            <h3 class="c-row__title">注销账号</h3>
            <p class="c-row__text">删除邮箱、游戏 ID 和联系方式，昵称改为「已注销用户」。不能恢复。</p>
          </div>
          <a href="/me/delete/" class="c-btn c-btn--danger">注销账号</a>
        </li>
      </ul>
      <CMutationError
        :message="logout.message.value || exporting.message.value"
        :uncertain="logout.uncertain.value"
        :pending="logout.pending.value"
        @retry="logout.retry"
      />
    </section>
  </PersonalSessionLayout>
</template>
