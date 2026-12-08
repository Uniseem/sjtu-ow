<script lang="ts">
import type { LoadCtx } from "../router"
import { safeNext } from "@sjtu-ow/shared/navigation"
export async function load(ctx: LoadCtx) {
  return { title: "登录", next: safeNext(ctx.query.next), social: (await ctx.viewer()).site?.social_login === true, error: ctx.query.error === "provider" }
}
</script>
<script setup lang="ts">
import { computed, inject, ref } from "vue"
import { useHead } from "@unhead/vue"
import { postApiAuthLogin } from "@sjtu-ow/api"
import AuthLayout from "@sjtu-ow/ui/AuthLayout.vue"
import AuthError from "@sjtu-ow/ui/AuthError.vue"
import CField from "@sjtu-ow/ui/CField.vue"
import { useApi } from "../api"
import { finishAccountAction, useAccountForm } from "../account-form"
import { beginSocialLogin, socialLoginStart } from "../social-login"
const providers = [
  { id: "wechat", label: "使用微信继续" },
  { id: "google", label: "使用 Google 邮箱继续" },
  { id: "github", label: "使用 GitHub 继续" },
]
const data = inject<{ next: string; social: boolean; error: boolean }>("page-data")
const next = computed(() => safeNext(data?.next))
const api = useApi()
const email = ref("")
const password = ref("")
const { pending, message, fields, submit } = useAccountForm()
const socialError = ref("")
async function continueSocial(event: SubmitEvent) {
  socialError.value = ""
  try {
    await beginSocialLogin(event)
  } catch {
    socialError.value = "登录未完成，请重新选择登录方式。"
  }
}
useHead({ title: "登录 · SJTU-OW" })
function login() {
  return submit(async () => {
    const result = await postApiAuthLogin(api, { email: email.value.trim(), password: password.value }, { unauthorized: "throw" })
    if (result.result === "verify_required") {
      finishAccountAction("/accounts/confirm-email/?" + new URLSearchParams({ email: email.value.trim(), next: next.value }))
    } else { finishAccountAction(next.value) }
  })
}
</script>
<template>
  <AuthLayout>
    <h1>登录或注册</h1>
    <form v-if="data?.social" method="post" :action="socialLoginStart" @submit.prevent="continueSocial">
      <AuthError v-if="data.error || socialError" :message="socialError || '登录未完成，请重新选择登录方式。'" />
      <input type="hidden" name="next" :value="next">
      <label class="c-check">
        <input type="checkbox" name="agree" value="yes" required>
        <span>我同意<a href="/terms/" class="c-link">用户协议</a>及<a href="/privacy/" class="c-link">隐私政策</a>，并同意将账号信息存储在境外服务器。</span>
      </label>
      <button v-for="provider in providers" :key="provider.id" type="submit" name="provider" :value="provider.id" class="c-btn c-btn--secondary c-btn--block">
        {{ provider.label }}
      </button>
    </form>
    <template v-else><p>还没有账号？<a :href="'/accounts/signup/' + (next !== '/' ? '?next=' + encodeURIComponent(next) : '')" class="c-link">注册</a></p>
    <form method="post" action="/accounts/login/" :aria-busy="pending || undefined" @submit.prevent="login">
      <AuthError :message="message" />
      <CField label="邮箱" input-id="id_login" required :errors="fields.email"><input id="id_login" v-model="email" type="email" name="login" autocomplete="email" placeholder="邮箱" maxlength="320" required></CField>
      <CField label="密码" input-id="id_password" required :errors="fields.password">
        <input id="id_password" v-model="password" type="password" name="password" placeholder="密码" autocomplete="current-password" required>
      </CField>
      <input v-if="next !== '/'" type="hidden" name="next" :value="next">
      <div><button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="pending">登录</button></div>
    </form>
    <p class="c-auth__foot"><a href="/accounts/password/reset/" class="c-link">忘记密码？</a></p>
    </template>
  </AuthLayout>
</template>
