<script lang="ts">
import type { LoadCtx } from "../router"
import { safeNext } from "@sjtu-ow/shared/navigation"
export async function load(ctx: LoadCtx) {
  return { title: "注册", next: safeNext(ctx.query.next, "/me/"), social: (await ctx.viewer()).site?.social_login === true, error: ctx.query.error === "provider" }
}
</script>
<script setup lang="ts">
import { computed, inject, ref } from "vue"
import { useHead } from "@unhead/vue"
import { postApiAuthRegister } from "@sjtu-ow/api"
import AuthLayout from "@sjtu-ow/ui/AuthLayout.vue"
import AuthError from "@sjtu-ow/ui/AuthError.vue"
import AuthNewPasswords from "@sjtu-ow/ui/AuthNewPasswords.vue"
import CField from "@sjtu-ow/ui/CField.vue"
import SocialAuthColumn from "../components/SocialAuthColumn.vue"
import { useApi } from "../api"
import { finishAccountAction, useAccountForm } from "../account-form"

const data = inject<{ next: string; social?: boolean; error?: boolean }>("page-data")
const next = computed(() => safeNext(data?.next, "/me/"))
const loginHref = computed(() => "/accounts/login/" + (next.value !== "/me/" ? "?next=" + encodeURIComponent(next.value) : ""))
const api = useApi()
const email = ref("")
const nickname = ref("")
const password = ref("")
const confirmation = ref("")
const sjtu = ref("")
const agreeTerms = ref(false)
const agreeCrossBorder = ref(false)
const { pending, message, fields, submit } = useAccountForm()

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
        agree_cross_border: agreeCrossBorder.value,
      },
      { unauthorized: "throw" },
    )
    finishAccountAction("/accounts/confirm-email/?" + new URLSearchParams({ email: result.email, next: next.value, welcome: "1" }))
  })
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
          <CField label="我同意将个人信息存储在境外服务器" kind="checkbox" input-id="id_agreed_cross_border" required :errors="fields.agree_cross_border"><input id="id_agreed_cross_border" v-model="agreeCrossBorder" type="checkbox" name="agreed_cross_border" required></CField>
          <p class="flex flex-wrap gap-4 text-sm"><a href="/terms/" class="c-link" target="_blank" rel="noopener">用户协议</a><a href="/privacy/" class="c-link" target="_blank" rel="noopener">隐私政策</a></p>
          <input v-if="next !== '/me/'" type="hidden" name="next" :value="next">
          <div><button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="pending">注册</button></div>
        </form>
      </div>
    </div>
    <template v-else>
      <p>已经有账号？<a :href="loginHref" class="c-link">登录</a></p>
      <form method="post" action="/accounts/signup/" :aria-busy="pending || undefined" @submit.prevent="signup">
        <AuthError :message="message" />
        <CField label="邮箱" input-id="id_email" required :errors="fields.email"><input id="id_email" v-model="email" type="email" name="email" autocomplete="email" maxlength="320" required></CField>
        <CField label="昵称" input-id="id_nickname" required :errors="fields.nickname"><input id="id_nickname" v-model="nickname" type="text" name="nickname" autocomplete="nickname" maxlength="16" minlength="2" required></CField>
        <AuthNewPasswords v-model:password="password" v-model:confirmation="confirmation" fresh :errors="fields" />
        <CField label="是否来自上海交通大学" kind="group" required :errors="fields.is_sjtu">
          <div id="id_is_sjtu"><div><label for="id_is_sjtu_0"><input id="id_is_sjtu_0" v-model="sjtu" type="radio" name="is_sjtu" value="true" required> 是</label></div><div><label for="id_is_sjtu_1"><input id="id_is_sjtu_1" v-model="sjtu" type="radio" name="is_sjtu" value="false" required> 否</label></div></div>
        </CField>
        <CField label="我已阅读并同意用户协议和隐私政策" kind="checkbox" input-id="id_agreed_terms" required :errors="fields.agree_terms"><input id="id_agreed_terms" v-model="agreeTerms" type="checkbox" name="agreed_terms" required></CField>
        <CField label="我同意将个人信息存储在境外服务器" kind="checkbox" input-id="id_agreed_cross_border" required :errors="fields.agree_cross_border"><input id="id_agreed_cross_border" v-model="agreeCrossBorder" type="checkbox" name="agreed_cross_border" required></CField>
        <p class="flex flex-wrap gap-4"><a href="/terms/" class="c-link" target="_blank" rel="noopener">用户协议</a><a href="/privacy/" class="c-link" target="_blank" rel="noopener">隐私政策</a></p>
        <input v-if="next !== '/me/'" type="hidden" name="next" :value="next">
        <div><button type="submit" class="c-btn c-btn--primary c-btn--block" :disabled="pending">注册</button></div>
      </form>
    </template>
  </AuthLayout>
</template>
