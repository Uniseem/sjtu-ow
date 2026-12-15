<script lang="ts">
import type { LoadCtx } from "../router"
import { PageRedirect, safeNext } from "@sjtu-ow/shared/navigation"
import { getApiAuthEmailState, getApiAuthVerifyEmailState } from "@sjtu-ow/api"
export async function load(ctx: LoadCtx) {
  if (ctx.query.mode === "change") {
    const state = await getApiAuthEmailState(ctx.api)
    if (!state.pending_email) throw new PageRedirect("/accounts/email/")
    return { title: "邮箱验证", email: state.pending_email, next: "/accounts/email/", change: true }
  }
  const state = await getApiAuthVerifyEmailState(ctx.api)
  if (!state.active || !state.email) throw new PageRedirect("/accounts/login/")
  const email = state.email
  return { title: "邮箱验证", email, next: safeNext(ctx.query.next, "/me/"), change: false }
}
</script>
<script setup lang="ts">
import { computed, inject, ref } from "vue"
import { useHead } from "@unhead/vue"
import { postApiAuthVerifyEmail, postApiAuthResendCode, postApiAuthLogout, postApiAuthEmailChange, postApiAuthEmailChangeConfirm, ApiError } from "@sjtu-ow/api"
import AuthLayout from "@sjtu-ow/ui/AuthLayout.vue"
import AuthError from "@sjtu-ow/ui/AuthError.vue"
import CField from "@sjtu-ow/ui/CField.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import { useApi } from "../api"
import { useViewer } from "../viewer"
import { finishAccountAction, useAccountForm, useCodeCooldown } from "../account-form"
const data = inject<{ email: string; next: string; change: boolean }>("page-data")
const email = computed(() => data?.email ?? "")
const api = useApi()
const viewer = useViewer()
const code = ref("")
const sent = ref(false)
const { pending, message, fields, submit } = useAccountForm()
const { seconds, start } = useCodeCooldown()
useHead({ title: "邮箱验证 · SJTU-OW" })
function verify() {
  return submit(async () => {
    if (data?.change) await postApiAuthEmailChangeConfirm(api, { code: code.value.trim() })
    else {
      try {
        await postApiAuthVerifyEmail(api, { email: email.value, code: code.value.trim() }, { unauthorized: "throw" })
      } catch (error) {
        if (error instanceof ApiError && error.status === 422) {
          const state = await getApiAuthVerifyEmailState(api)
          if (!state.active) { finishAccountAction("/accounts/login/"); return }
        }
        throw error
      }
    }
    finishAccountAction(safeNext(data?.next, "/me/"))
  })
}
function resend() {
  if (seconds.value || pending.value) return
  return submit(async () => {
    try {
      if (data?.change) await postApiAuthEmailChange(api, { new_email: email.value })
      else await postApiAuthResendCode(api, { email: email.value }, { unauthorized: "throw" })
      sent.value = true
      start()
    } catch (error) {
      if (error instanceof ApiError && error.status === 429) start(error.retryAfter)
      throw error
    }
  })
}
function cancel() { return submit(async () => { if (viewer.user) await postApiAuthLogout(api); finishAccountAction("/accounts/login/") }) }
</script>
<template>
  <AuthLayout>
    <h1>输入邮箱验证码</h1>
    <div class="c-auth__verify-pane">
      <div class="c-auth__verify-box" role="status">
        <CIcon name="mail" class="c-auth__verify-icon" />
        <div class="min-w-0">
          <p class="c-auth__verify-lead">6 位数字验证码已发送至</p>
          <p class="c-auth__verify-email font-code"><a :href="'mailto:' + email" class="c-link">{{ email }}</a></p>
          <p class="c-auth__verify-hint">验证码 15 分钟内有效，如未收到请检查垃圾邮件箱。</p>
        </div>
      </div>
      <form method="post" action="/accounts/confirm-email/" :aria-busy="pending || undefined" @submit.prevent="verify">
        <AuthError :message="message" />
        <CField label="验证码" input-id="id_code" required :errors="fields.code">
          <input
            id="id_code"
            v-model="code"
            type="text"
            name="code"
            class="c-auth__code-input"
            inputmode="numeric"
            pattern="[0-9]*"
            maxlength="6"
            placeholder="000000"
            autocomplete="one-time-code"
            required
          >
        </CField>
        <input v-if="data?.next" type="hidden" name="next" :value="data.next">
        <div><button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="pending">确认并继续</button></div>
      </form>
      <p v-if="sent" role="status" class="c-autosave" data-state="saved"><CIcon name="check-circle" /><span>验证码已重新发送，请检查邮箱。</span></p>
      <div class="c-auth__verify-actions">
        <form method="post" action="/accounts/confirm-email/" @submit.prevent="resend">
          <input type="hidden" name="action" value="resend">
          <button type="submit" class="c-btn c-btn--secondary c-btn--sm" :disabled="pending || seconds > 0">{{ seconds ? seconds + ' 秒后可重新发送' : '重新发送验证码' }}</button>
        </form>
        <form v-if="!data?.change" method="post" action="/accounts/logout/" @submit.prevent="cancel">
          <input type="hidden" name="next" value="/accounts/login/">
          <button type="submit" class="c-btn c-btn--quiet c-btn--sm" :disabled="pending">返回登录</button>
        </form>
      </div>
    </div>
  </AuthLayout>
</template>
