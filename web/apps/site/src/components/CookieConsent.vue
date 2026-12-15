<script lang="ts">
export const OPEN_COOKIE_SETTINGS_EVENT = "sjtuow:cookie-settings"
</script>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, reactive, ref } from "vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"

const STORAGE_KEY = "sjtuow_cookie_consent_v1"
const COOKIE_NAME = "sjtuow_cookie_consent"

type ConsentPrefs = {
  necessary: true
  functional: boolean
  analytics: boolean
  updatedAt: string
}

const open = ref(false)
const customizing = ref(false)
const prefs = reactive({
  functional: true,
  analytics: false,
})

function readSavedConsent(): ConsentPrefs | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (raw) {
      const parsed = JSON.parse(raw) as Partial<ConsentPrefs>
      if (typeof parsed.functional === "boolean" && typeof parsed.analytics === "boolean") {
        return {
          necessary: true,
          functional: parsed.functional,
          analytics: parsed.analytics,
          updatedAt: typeof parsed.updatedAt === "string" ? parsed.updatedAt : "",
        }
      }
    }
  } catch {
    // Ignore storage access errors in restricted modes.
  }
  const match = document.cookie.match(new RegExp(`(?:^|;\\s*)${COOKIE_NAME}=([^;]+)`))
  if (!match) return null
  const val = decodeURIComponent(match[1])
  if (val === "all") return { necessary: true, functional: true, analytics: true, updatedAt: "" }
  if (val === "necessary") return { necessary: true, functional: false, analytics: false, updatedAt: "" }
  if (val.startsWith("custom:")) {
    return {
      necessary: true,
      functional: val.includes("f1"),
      analytics: val.includes("a1"),
      updatedAt: "",
    }
  }
  return null
}

function persistConsent(functional: boolean, analytics: boolean, cookieToken: string): void {
  const record: ConsentPrefs = {
    necessary: true,
    functional,
    analytics,
    updatedAt: new Date().toISOString(),
  }
  prefs.functional = functional
  prefs.analytics = analytics
  try {
    window.localStorage.setItem(STORAGE_KEY, JSON.stringify(record))
  } catch {
    // Fall back to cookie persistence below.
  }
  const secure = window.location.protocol === "https:" ? "; Secure" : ""
  document.cookie = `${COOKIE_NAME}=${encodeURIComponent(cookieToken)}; Max-Age=31536000; Path=/; SameSite=Lax${secure}`
  open.value = false
  customizing.value = false
}

function acceptAll(): void {
  persistConsent(true, true, "all")
}

function acceptNecessaryOnly(): void {
  persistConsent(false, false, "necessary")
}

function saveCustom(): void {
  const token = `custom:${prefs.functional ? "f1" : "f0"}-${prefs.analytics ? "a1" : "a0"}`
  persistConsent(prefs.functional, prefs.analytics, token)
}

function reopenSettings(): void {
  const saved = readSavedConsent()
  if (saved) {
    prefs.functional = saved.functional
    prefs.analytics = saved.analytics
  }
  customizing.value = true
  open.value = true
}

onMounted(() => {
  const saved = readSavedConsent()
  if (!saved) {
    open.value = true
  } else {
    prefs.functional = saved.functional
    prefs.analytics = saved.analytics
  }
  window.addEventListener(OPEN_COOKIE_SETTINGS_EVENT, reopenSettings)
})

onBeforeUnmount(() => {
  if (typeof window !== "undefined") {
    window.removeEventListener(OPEN_COOKIE_SETTINGS_EVENT, reopenSettings)
  }
})
</script>

<template>
  <aside
    v-if="open"
    class="c-cookie"
    role="region"
    aria-label="Cookie 与隐私偏好"
    data-cookie-banner
  >
    <div class="c-cookie__inner">
      <div class="c-cookie__main">
        <div class="c-cookie__copy">
          <p class="c-cookie__title">
            <CIcon name="shield" class="c-cookie__icon" />
            <span>Cookie 与隐私偏好</span>
          </p>
          <p class="c-cookie__desc">
            我们使用严格必要的 Cookie 维持登录状态与站点安全防护，并可根据你的选择启用功能偏好记忆与匿名体验统计。我们不使用任何跨站广告追踪。详情请参阅
            <a href="/privacy/" class="c-cookie__link">隐私政策</a>
            与
            <a href="/terms/" class="c-cookie__link">用户协议</a>。
          </p>
        </div>

        <div class="c-cookie__actions">
          <button
            v-if="!customizing"
            type="button"
            class="c-btn c-cookie__btn-ghost"
            @click="customizing = true"
          >管理偏好</button>
          <button
            v-else
            type="button"
            class="c-btn c-cookie__btn-ghost"
            @click="saveCustom"
          >保存偏好</button>
          <button
            type="button"
            class="c-btn c-cookie__btn-secondary"
            @click="acceptNecessaryOnly"
          >仅必要 Cookie</button>
          <button
            type="button"
            class="c-btn c-btn--primary c-cookie__btn-primary"
            @click="acceptAll"
          >全部接受</button>
        </div>
      </div>

      <div v-if="customizing" class="c-cookie__prefs" data-cookie-prefs>
        <div class="c-cookie__pref">
          <div class="c-cookie__pref-head">
            <span class="c-cookie__pref-name">严格必要 Cookie</span>
            <span class="c-cookie__badge">始终启用</span>
          </div>
          <p class="c-cookie__pref-desc">用于账号会话保持、CSRF 防护、验证码安全流程与记住你的 Cookie 选择。</p>
        </div>

        <label class="c-cookie__pref c-cookie__pref--toggle" for="cookie-pref-functional">
          <span class="c-cookie__pref-head">
            <span class="c-cookie__pref-name">功能与界面偏好</span>
            <input id="cookie-pref-functional" v-model="prefs.functional" type="checkbox" class="c-cookie__checkbox">
          </span>
          <span class="c-cookie__pref-desc">记住你在站内的阅读、展示与界面交互偏好设置。</span>
        </label>

        <label class="c-cookie__pref c-cookie__pref--toggle" for="cookie-pref-analytics">
          <span class="c-cookie__pref-head">
            <span class="c-cookie__pref-name">匿名体验统计</span>
            <input id="cookie-pref-analytics" v-model="prefs.analytics" type="checkbox" class="c-cookie__checkbox">
          </span>
          <span class="c-cookie__pref-desc">用于匿名衡量页面性能与稳定性以持续改进社区体验，不关联第三方广告。</span>
        </label>
      </div>
    </div>
  </aside>
</template>
