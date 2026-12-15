<script setup lang="ts">
import { useViewer } from "../viewer"
import { shanghaiYear } from "@sjtu-ow/shared/time"
import { runsAdmin } from "@sjtu-ow/shared/navigation"
import BrandMark from "./BrandMark.vue"
import { OPEN_COOKIE_SETTINGS_EVENT } from "./CookieConsent.vue"

// The footer (design-next 325): the brand, the link columns (the account
// column follows the viewer), and the base row with the site's standing
// and the game art's owner (THIRD_PARTY_NOTICES).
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
      <div class="c-footer__legal">
        <span>© {{ shanghaiYear() }} SJTU-OW</span>
        <span>学生社团自办网站</span>
        <span>不是上海交通大学官方网站</span>
        <span>与游戏开发商、运营商无关</span>
        <span>游戏图片版权归暴雪娱乐所有</span>
        <span>字体使用 HarmonyOS Sans</span>
      </div>
    </div>
  </footer>
</template>
