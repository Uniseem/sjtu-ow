<script setup lang="ts">
import { ref } from "vue"
import AuthError from "@sjtu-ow/ui/AuthError.vue"
import { beginSocialLogin, socialLoginStart } from "../social-login"

defineProps<{
  heading: string
  next: string
  initialError?: boolean
}>()

const providers = [
  { id: "wechat", label: "使用微信继续" },
  { id: "google", label: "使用 Google 继续" },
  { id: "github", label: "使用 GitHub 继续" },
] as const

const socialError = ref("")

async function continueSocial(event: SubmitEvent) {
  socialError.value = ""
  try {
    await beginSocialLogin(event)
  } catch {
    socialError.value = "登录未完成，请重新选择登录方式。"
  }
}
</script>

<template>
  <div class="c-auth__colhead">
    <h2>{{ heading }}</h2>
  </div>
  <form method="post" :action="socialLoginStart" @submit.prevent="continueSocial">
    <AuthError v-if="initialError || socialError" :message="socialError || '登录未完成，请重新选择登录方式。'" />
    <input type="hidden" name="next" :value="next">
    <div class="c-auth__providers">
      <button
        v-for="provider in providers"
        :key="provider.id"
        type="submit"
        name="provider"
        :value="provider.id"
        :class="['c-btn', 'c-btn--secondary', 'c-btn--block', 'c-auth__provider', `c-auth__provider--${provider.id}`]"
      >
        <svg v-if="provider.id === 'wechat'" class="c-auth__provider-icon" viewBox="0 0 24 24" aria-hidden="true">
          <path fill="currentColor" d="M9.2 4C4.9 4 1.5 6.9 1.5 10.5c0 2 1.1 3.8 2.8 5l-.7 2.2 2.4-1.2c1 .3 2.1.5 3.2.5.4 0 .8 0 1.2-.1-.3-.8-.4-1.6-.4-2.4 0-3.5 3.3-6.3 7.4-6.3.4 0 .8 0 1.1.1C17.8 5.8 13.9 4 9.2 4zm-2.5 3.8c.6 0 1 .4 1 1s-.4 1-1 1-1-.4-1-1 .4-1 1-1zm5 0c.6 0 1 .4 1 1s-.4 1-1 1-1-.4-1-1 .4-1 1-1zm5.7 1.7c-3.6 0-6.4 2.4-6.4 5.4s2.9 5.4 6.4 5.4c.9 0 1.7-.2 2.5-.4l2 1-.6-1.8c1.5-1 2.5-2.5 2.5-4.2 0-3-2.9-5.4-6.4-5.4zm-2.1 3.2c.5 0 .9.4.9.9s-.4.9-.9.9-.9-.4-.9-.9.4-.9.9-.9zm4.3 0c.5 0 .9.4.9.9s-.4.9-.9.9-.9-.4-.9-.9.4-.9.9-.9z" />
        </svg>
        <svg v-else-if="provider.id === 'google'" class="c-auth__provider-icon" viewBox="0 0 24 24" aria-hidden="true">
          <path fill="#4285F4" d="M21.8 12.2c0-.7-.1-1.4-.2-2H12v3.9h5.5c-.2 1.3-1 2.4-2.1 3.1v2.6h3.4c2-1.8 3-4.5 3-7.6z" />
          <path fill="#34A853" d="M12 22c2.7 0 5-.9 6.7-2.4l-3.4-2.6c-.9.6-2.1 1-3.3 1-2.6 0-4.8-1.7-5.6-4.1H2.9v2.7C4.6 19.9 8 22 12 22z" />
          <path fill="#FBBC05" d="M6.4 13.9c-.2-.6-.3-1.2-.3-1.9s.1-1.3.3-1.9V7.4H2.9C2.3 8.8 2 10.4 2 12s.3 3.2.9 4.6l3.5-2.7z" />
          <path fill="#EA4335" d="M12 6c1.5 0 2.8.5 3.9 1.5l2.9-2.9C17 2.9 14.7 2 12 2 8 2 4.6 4.1 2.9 7.4l3.5 2.7C7.2 7.7 9.4 6 12 6z" />
        </svg>
        <svg v-else class="c-auth__provider-icon" viewBox="0 0 24 24" aria-hidden="true">
          <path fill="currentColor" d="M12 2C6.48 2 2 6.58 2 12.26c0 4.53 2.87 8.37 6.84 9.73.5.1.68-.22.68-.49 0-.24-.01-1.04-.01-1.88-2.78.62-3.37-1.21-3.37-1.21-.45-1.18-1.11-1.5-1.11-1.5-.91-.64.07-.63.07-.63 1 .07 1.53 1.06 1.53 1.06.9 1.57 2.35 1.12 2.92.85.09-.67.35-1.12.63-1.38-2.22-.26-4.56-1.14-4.56-5.08 0-1.12.39-2.04 1.03-2.76-.1-.26-.45-1.3.1-2.72 0 0 .84-.28 2.75 1.05A9.35 9.35 0 0 1 12 6.84c.85 0 1.71.12 2.51.35 1.91-1.33 2.75-1.05 2.75-1.05.55 1.42.2 2.46.1 2.72.64.72 1.03 1.64 1.03 2.76 0 3.95-2.34 4.81-4.57 5.07.36.32.68.94.68 1.9 0 1.37-.01 2.48-.01 2.82 0 .27.18.59.69.49A10.26 10.26 0 0 0 22 12.26C22 6.58 17.52 2 12 2z" />
        </svg>
        <span>{{ provider.label }}</span>
      </button>
    </div>
    <label class="c-check c-auth__social-agree">
      <input type="checkbox" name="agree" value="yes" required>
      <span>我同意<a href="/terms/" class="c-link" target="_blank" rel="noopener">用户协议</a>及<a href="/privacy/" class="c-link" target="_blank" rel="noopener">隐私政策</a>，并同意将账号信息存储在境外服务器。</span>
    </label>
  </form>
</template>
