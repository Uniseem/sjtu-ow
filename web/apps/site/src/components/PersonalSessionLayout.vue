<script setup lang="ts">
import { computed } from "vue"
import MeLayout from "@sjtu-ow/ui/MeLayout.vue"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import { PERSONAL_NAV, readRecord } from "../personal"
import type { ViewerUser } from "../viewer"

const props = defineProps<{ title: string; current: string; user: ViewerUser }>()
const context = computed(() => readRecord(props.user))
const person = computed(() => ({
  id: props.user.id,
  nickname: props.user.nickname,
  avatar_image_id: typeof context.value?.avatar_image_id === "number" ? context.value.avatar_image_id : undefined,
  avatar_url: typeof context.value?.avatar_url === "string" ? context.value.avatar_url : undefined,
  default_avatar_image_id: typeof context.value?.default_avatar_image_id === "number" ? context.value.default_avatar_image_id : undefined,
  default_avatar_url: typeof props.user.id === "number" && Number.isFinite(props.user.id) ? heroAvatarPlaceholder(props.user.id) : undefined,
  is_active: true,
}))
</script>

<template>
  <MeLayout :title="title" :current="current" :user="person" :nav="PERSONAL_NAV" :gaps="[]">
    <template #actions><slot name="actions" /></template>
    <slot />
  </MeLayout>
</template>
