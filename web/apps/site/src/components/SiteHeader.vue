<script setup lang="ts">
import { useRoute } from "vue-router"
import { NAV, sectionOf } from "../sections"
import AccountArea from "./AccountArea.vue"
import BrandMark from "./BrandMark.vue"
import CIcon from "./CIcon.vue"
import SLink from "./SLink.vue"

// The masthead (design-next 325): a light bar floating 12px below the top
// of the window, as on the Overwatch site — brand, main nav, the account
// area, and on phones the drawer. The loadbar rides along its lower edge.
const route = useRoute()
const current = () => sectionOf(route.path)
</script>
<template>
  <header class="c-masthead">
    <div class="c-masthead__bar">
      <BrandMark />
      <nav class="c-nav font-nav" aria-label="主导航">
        <SLink v-for="item in NAV" :key="item.to" :to="item.to" :current="current() === item.section">
          {{ item.label }}
        </SLink>
      </nav>
      <div class="c-masthead__end">
        <div class="c-account"><AccountArea /></div>
        <details class="c-drawer lg:hidden">
          <summary class="c-iconbtn" aria-label="导航菜单">
            <span class="c-drawer__open"><CIcon name="menu" class="size-6" /></span>
            <span class="c-drawer__close"><CIcon name="close" class="size-6" /></span>
          </summary>
          <div class="c-drawer__panel">
            <nav class="c-drawer__nav font-nav" aria-label="主导航">
              <SLink v-for="item in NAV" :key="item.to" :to="item.to" :current="current() === item.section">
                {{ item.label }}
              </SLink>
            </nav>
            <nav class="c-drawer__more font-nav" aria-label="更多">
              <a href="/me/">个人中心</a>
              <a href="/about/">关于站点</a>
              <a href="/privacy/">隐私政策</a>
            </nav>
          </div>
        </details>
      </div>
      <div class="c-loadbar" aria-hidden="true"></div>
    </div>
  </header>
</template>
