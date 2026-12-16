<script setup lang="ts">
import { useViewer } from "../viewer"
import { runsAdmin } from "@sjtu-ow/shared/navigation"
import BrandMark from "./BrandMark.vue"
import { OPEN_COOKIE_SETTINGS_EVENT } from "./CookieConsent.vue"

// The footer (design-next 325, 372): brand and link columns only; small-print
// disclaimers removed and HarmonyOS Sans attribution moved to /about/.
const viewer = useViewer()
function openCookieSettings(): void {
  if (typeof window !== "undefined") {
    window.dispatchEvent(new CustomEvent(OPEN_COOKIE_SETTINGS_EVENT))
  }
}
</script>
<template>
  <footer class="c-footer">
    <div class="l-container">
      <div class="c-footer__grid">
        <div>
          <BrandMark />
        </div>
        <div class="c-footer__links">
          <nav class="c-footer__col font-nav" aria-label="社区">
            <h2 class="c-footer__head">社区</h2>
            <a href="/news/">新闻</a>
            <a href="/teams/">战队</a>
            <a href="/members/">成员</a>
          </nav>
          <nav class="c-footer__col font-nav" aria-label="参与">
            <h2 class="c-footer__head">参与</h2>
            <a href="/tournaments/">活动</a>
          </nav>
          <nav class="c-footer__col font-nav" aria-label="账号">
            <h2 class="c-footer__head">账号</h2>
            <template v-if="viewer.user">
              <a v-if="runsAdmin(viewer.user)" href="/admin/" data-admin-link>管理后台</a>
              <a href="/me/">个人中心</a>
              <a href="/me/registrations/">我的报名</a>
            </template>
            <template v-else>
              <a href="/accounts/login/">登录</a>
              <a href="/accounts/signup/">注册</a>
            </template>
          </nav>
          <nav class="c-footer__col font-nav" aria-label="关于本站">
            <h2 class="c-footer__head">关于</h2>
            <a href="/about/">关于我们</a>
            <a href="/terms/">用户协议</a>
            <a href="/privacy/">隐私政策</a>
            <button type="button" class="c-footer__cookie-btn" @click="openCookieSettings">Cookie 设置</button>
          </nav>
        </div>
      </div>
    </div>
  </footer>
</template>
