<script lang="ts">
import type { LoadCtx } from "../router"
import { safeNext } from "@sjtu-ow/shared/navigation"
export async function load(ctx: LoadCtx) {
  return { title: "注册", next: safeNext(ctx.query.next, "/me/"), social: (await ctx.viewer()).site?.social_login === true, error: ctx.query.error === "provider" }
}
</script>
<script setup lang="ts">
import { computed, inject, nextTick, ref } from "vue"
import { useHead } from "@unhead/vue"
import { postApiAuthRegister, postApiAuthResendCode, postApiAuthVerifyEmail, getApiAuthVerifyEmailState, ApiError } from "@sjtu-ow/api"
import AuthLayout from "@sjtu-ow/ui/AuthLayout.vue"
import AuthError from "@sjtu-ow/ui/AuthError.vue"
import AuthNewPasswords from "@sjtu-ow/ui/AuthNewPasswords.vue"
import CField from "@sjtu-ow/ui/CField.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import SocialAuthColumn from "../components/SocialAuthColumn.vue"
import { useApi } from "../api"
import { finishAccountAction, useAccountForm, useCodeCooldown } from "../account-form"

const data = inject<{ next: string; social?: boolean; error?: boolean }>("page-data")
const next = computed(() => safeNext(data?.next, "/me/"))
const loginHref = computed(() => "/accounts/login/" + (next.value !== "/me/" ? "?next=" + encodeURIComponent(next.value) : ""))
const api = useApi()

const step = ref<"register" | "verify">("register")
const pendingEmail = ref("")
const email = ref("")
const nickname = ref("")
const password = ref("")
const confirmation = ref("")
const sjtu = ref("")
const agreeTerms = ref(false)

const code = ref("")
const codeInput = ref<HTMLInputElement | null>(null)
const resent = ref(false)
const { pending, message, fields, submit } = useAccountForm()
const verifyForm = useAccountForm()
const { seconds, start: startCooldown } = useCodeCooldown()

useHead({ title: "注册 · SJTU-OW" })

function signup() {
  return submit(async () => {
    const result = await postApiAuthRegister(
      api,
      {
        email: email.value.trim(),
        nickname: nickname.value.trim(),
        password: password.value,
        confirm_password: confirmation.value,
        is_sjtu: sjtu.value === "" ? null : sjtu.value === "true",
        agree_terms: agreeTerms.value,
      },
      { unauthorized: "throw" },
    )
    pendingEmail.value = result.email || email.value.trim()
    code.value = ""
    resent.value = false
    step.value = "verify"
    startCooldown()
    await nextTick()
    codeInput.value?.focus()
  })
}

function verifyCode() {
  return verifyForm.submit(async () => {
    try {
      await postApiAuthVerifyEmail(
        api,
        { email: pendingEmail.value, code: code.value.trim() },
        { unauthorized: "throw" },
      )
    } catch (error) {
      if (error instanceof ApiError && error.status === 422) {
        const state = await getApiAuthVerifyEmailState(api)
        if (!state.active) {
          finishAccountAction(loginHref.value)
          return
        }
      }
      throw error
    }
    finishAccountAction(next.value)
  })
}

function resendCode() {
  if (seconds.value > 0 || verifyForm.pending.value) return
  return verifyForm.submit(async () => {
    try {
      await postApiAuthResendCode(api, { email: pendingEmail.value }, { unauthorized: "throw" })
      resent.value = true
      startCooldown()
    } catch (error) {
      if (error instanceof ApiError && error.status === 429) startCooldown(error.retryAfter)
      throw error
    }
  })
}

function backToRegister() {
  step.value = "register"
  code.value = ""
  resent.value = false
}
</script>
<template>
  <AuthLayout :wide="Boolean(data?.social)">
    <h1>注册</h1>
    <div v-if="data?.social" class="c-auth__cols">
      <div class="c-auth__col c-auth__col--social">
        <SocialAuthColumn heading="第三方快捷注册" :next="next" :initial-error="data.error" />
      </div>
      <div class="c-auth__sep" aria-hidden="true"><span>或</span></div>
      <div class="c-auth__col c-auth__col--email">
        <template v-if="step === 'register'">
          <div class="c-auth__colhead">
            <h2>邮箱注册</h2>
            <a :href="loginHref" class="c-link text-sm">已有账号？去登录</a>
          </div>
          <form method="post" action="/accounts/signup/" :aria-busy="pending || undefined" @submit.prevent="signup">
            <AuthError :message="message" />
            <CField label="邮箱" input-id="id_email" required :errors="fields.email"><input id="id_email" v-model="email" type="email" name="email" autocomplete="email" maxlength="320" required></CField>
            <CField label="昵称" input-id="id_nickname" required :errors="fields.nickname"><input id="id_nickname" v-model="nickname" type="text" name="nickname" autocomplete="nickname" maxlength="16" minlength="2" required></CField>
            <AuthNewPasswords v-model:password="password" v-model:confirmation="confirmation" fresh :errors="fields" />
            <CField label="是否来自上海交通大学" kind="group" required :errors="fields.is_sjtu">
              <div id="id_is_sjtu" class="flex flex-wrap gap-4"><label for="id_is_sjtu_0" class="c-check"><input id="id_is_sjtu_0" v-model="sjtu" type="radio" name="is_sjtu" value="true" required><span>是</span></label><label for="id_is_sjtu_1" class="c-check"><input id="id_is_sjtu_1" v-model="sjtu" type="radio" name="is_sjtu" value="false" required><span>否</span></label></div>
            </CField>
            <CField label="我已阅读并同意用户协议和隐私政策" kind="checkbox" input-id="id_agreed_terms" required :errors="fields.agree_terms"><input id="id_agreed_terms" v-model="agreeTerms" type="checkbox" name="agreed_terms" required></CField>
            <p class="flex flex-wrap gap-4 text-sm"><a href="/terms/" class="c-link" target="_blank" rel="noopener">用户协议</a><a href="/privacy/" class="c-link" target="_blank" rel="noopener">隐私政策</a></p>
            <input v-if="next !== '/me/'" type="hidden" name="next" :value="next">
            <div><button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="pending">发送验证码并注册</button></div>
          </form>
        </template>

        <template v-else>
          <div class="c-auth__colhead">
            <h2>验证注册邮箱</h2>
            <span class="c-auth__step-badge">第 2 步 / 共 2 步</span>
          </div>
          <div class="c-auth__verify-pane" data-signup-verify>
            <div class="c-auth__verify-box" role="status">
              <CIcon name="mail" class="c-auth__verify-icon" />
              <div class="min-w-0">
                <p class="c-auth__verify-lead">6 位数字验证码已发送至</p>
                <p class="c-auth__verify-email font-code">{{ pendingEmail }}</p>
                <p class="c-auth__verify-hint">验证码 15 分钟内有效，如未收到请检查垃圾邮件箱。</p>
              </div>
            </div>
            <form method="post" action="/accounts/confirm-email/" :aria-busy="verifyForm.pending.value || undefined" @submit.prevent="verifyCode">
              <AuthError :message="verifyForm.message.value" />
              <CField label="邮箱验证码" input-id="id_signup_code" required :errors="verifyForm.fields.value.code">
                <input
                  id="id_signup_code"
                  ref="codeInput"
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
              <div>
                <button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="verifyForm.pending.value">验证并完成注册</button>
              </div>
            </form>
            <p v-if="resent" role="status" class="c-autosave" data-state="saved"><CIcon name="check-circle" /><span>新的验证码已发送至邮箱。</span></p>
            <div class="c-auth__verify-actions">
              <button
                type="button"
                class="c-btn c-btn--secondary c-btn--sm"
                :disabled="verifyForm.pending.value || seconds > 0"
                @click="resendCode"
              >{{ seconds > 0 ? `${seconds} 秒后可重新发送` : "重新发送验证码" }}</button>
              <button
                type="button"
                class="c-btn c-btn--quiet c-btn--sm"
                :disabled="verifyForm.pending.value"
                @click="backToRegister"
              >返回修改邮箱</button>
            </div>
          </div>
        </template>
      </div>
    </div>
    <template v-else>
      <template v-if="step === 'register'">
        <p>已经有账号？<a :href="loginHref" class="c-link">登录</a></p>
        <form method="post" action="/accounts/signup/" :aria-busy="pending || undefined" @submit.prevent="signup">
          <AuthError :message="message" />
          <CField label="邮箱" input-id="id_email" required :errors="fields.email"><input id="id_email" v-model="email" type="email" name="email" autocomplete="email" maxlength="320" required></CField>
          <CField label="昵称" input-id="id_nickname" required :errors="fields.nickname"><input id="id_nickname" v-model="nickname" type="text" name="nickname" autocomplete="nickname" maxlength="16" minlength="2" required></CField>
          <AuthNewPasswords v-model:password="password" v-model:confirmation="confirmation" fresh :errors="fields" />
          <CField label="是否来自上海交通大学" kind="group" required :errors="fields.is_sjtu">
            <div id="id_is_sjtu" class="flex flex-wrap gap-4"><label for="id_is_sjtu_0" class="c-check"><input id="id_is_sjtu_0" v-model="sjtu" type="radio" name="is_sjtu" value="true" required><span>是</span></label><label for="id_is_sjtu_1" class="c-check"><input id="id_is_sjtu_1" v-model="sjtu" type="radio" name="is_sjtu" value="false" required><span>否</span></label></div>
          </CField>
          <CField label="我已阅读并同意用户协议和隐私政策" kind="checkbox" input-id="id_agreed_terms" required :errors="fields.agree_terms"><input id="id_agreed_terms" v-model="agreeTerms" type="checkbox" name="agreed_terms" required></CField>
          <p class="flex flex-wrap gap-4 text-sm"><a href="/terms/" class="c-link" target="_blank" rel="noopener">用户协议</a><a href="/privacy/" class="c-link" target="_blank" rel="noopener">隐私政策</a></p>
          <input v-if="next !== '/me/'" type="hidden" name="next" :value="next">
          <div><button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="pending">发送验证码并注册</button></div>
        </form>
      </template>
      <template v-else>
        <div class="c-auth__verify-pane" data-signup-verify>
          <div class="c-auth__verify-box" role="status">
            <CIcon name="mail" class="c-auth__verify-icon" />
            <div class="min-w-0">
              <p class="c-auth__verify-lead">6 位数字验证码已发送至</p>
              <p class="c-auth__verify-email font-code">{{ pendingEmail }}</p>
              <p class="c-auth__verify-hint">验证码 15 分钟内有效，如未收到请检查垃圾邮件箱。</p>
            </div>
          </div>
          <form method="post" action="/accounts/confirm-email/" :aria-busy="verifyForm.pending.value || undefined" @submit.prevent="verifyCode">
            <AuthError :message="verifyForm.message.value" />
            <CField label="邮箱验证码" input-id="id_signup_code" required :errors="verifyForm.fields.value.code">
              <input
                id="id_signup_code"
                ref="codeInput"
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
            <div>
              <button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="verifyForm.pending.value">验证并完成注册</button>
            </div>
          </form>
          <p v-if="resent" role="status" class="c-autosave" data-state="saved"><CIcon name="check-circle" /><span>新的验证码已发送至邮箱。</span></p>
          <div class="c-auth__verify-actions">
            <button
              type="button"
              class="c-btn c-btn--secondary c-btn--sm"
              :disabled="verifyForm.pending.value || seconds > 0"
              @click="resendCode"
            >{{ seconds > 0 ? `${seconds} 秒后可重新发送` : "重新发送验证码" }}</button>
            <button
              type="button"
              class="c-btn c-btn--quiet c-btn--sm"
              :disabled="verifyForm.pending.value"
              @click="backToRegister"
            >返回修改邮箱</button>
          </div>
        </div>
      </template>
    </template>
  </AuthLayout>
</template>
