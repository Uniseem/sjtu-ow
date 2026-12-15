<script setup lang="ts">
import CAvatar from "@sjtu-ow/ui/CAvatar.vue"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import { runsAdmin } from "@sjtu-ow/shared/navigation"
import { computed } from "vue"
import { useViewer } from "../viewer"
import CIcon from "./CIcon.vue"

const viewer = useViewer()
const user = computed(() => {
  const u = viewer.user
  return u && typeof u.nickname === "string" && u.nickname ? u : null
})
const avatarPerson = computed(() => {
  const u = user.value
  if (!u) return { nickname: "" }
  const id = typeof u.id === "number" && Number.isFinite(u.id) ? u.id : undefined
  return {
    id,
    nickname: u.nickname,
    is_active: true,
    avatar_image_id: typeof u.avatar_image_id === "number" ? u.avatar_image_id : undefined,
    default_avatar_image_id: typeof u.default_avatar_image_id === "number" ? u.default_avatar_image_id : undefined,
    default_avatar_url: id !== undefined ? heroAvatarPlaceholder(id) : undefined,
  }
})
</script>
<template>
  <details v-if="user" class="c-menu">
    <summary :aria-label="`账号菜单：${user.nickname}`">
      <CAvatar :person="avatarPerson" size="sm" plain />
      <span class="hidden max-w-[8rem] truncate sm:inline">{{ user.nickname }}</span>
      <CIcon name="chevron-down" class="size-4 text-fg-2" />
    </summary>
    <div class="c-menu__panel">
      <template v-if="runsAdmin(user)">
        <a href="/admin/" data-admin-link>管理后台</a>
        <hr />
      </template>
      <a href="/me/">个人中心</a>
      <a href="/me/registrations/">我的报名</a>
      <hr />
      <a href="/accounts/logout/">退出</a>
    </div>
  </details>
  <template v-else>
    <a href="/accounts/login/" class="c-account__link">登录</a>
    <a href="/accounts/signup/" class="c-btn c-btn--primary c-btn--sm hidden sm:inline-flex">注册</a>
  </template>
</template>
