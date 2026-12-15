<script setup lang="ts">
import MeLayout from "@sjtu-ow/ui/MeLayout.vue"
import { PERSONAL_NAV } from "../personal"
import type { AvatarPerson } from "@sjtu-ow/ui/types"
import type { PersonalProfile } from "../pending-api"

defineProps<{
  title: string
  current: string
  profile: PersonalProfile
  user: AvatarPerson
}>()
</script>

<template>
  <MeLayout
    :title="title"
    :current="current"
    :user="user"
    :nav="PERSONAL_NAV"
    :gaps="[]"
  >
    <template #actions><slot name="actions" /></template>
    <slot />
  </MeLayout>
</template>
