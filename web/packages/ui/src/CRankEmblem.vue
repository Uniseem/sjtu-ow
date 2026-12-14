<script setup lang="ts">
import { computed } from "vue"
import { rankDivisionWing, rankEmblem } from "@sjtu-ow/shared/pictures"
// A rank as the game shows it (design-next 326): the official tier emblem
// with the division beside it; large spells the rank out and adds the
// official division wing. 前 500 has no emblem and stays a word.
const props = withDefaults(defineProps<{ label?: string | null; stale?: boolean; large?: boolean }>(), { label: "", stale: false, large: false })
const rank = computed(() => rankEmblem(props.label))
const name = computed(() => (rank.value ? `${rank.value.tier} ${rank.value.division}`.trim() : "未定级"))
const wing = computed(() => (props.large && rank.value ? rankDivisionWing(rank.value.division) : null))
</script>
<template>
  <span v-if="!rank" class="c-emblem c-emblem--none">未定级</span>
  <span v-else :class="['c-emblem', { 'c-emblem--lg': large, 'is-stale': stale }]" :title="stale ? `${name}（段位已过期）` : name">
    <img v-if="rank.src" class="c-emblem__tier" :src="rank.src" alt="" width="80" height="80">
    <span v-if="large" class="c-emblem__label">
      <span class="c-emblem__name">{{ name }}</span>
      <img v-if="wing" class="c-emblem__wing" :src="wing" alt="" width="174" height="80">
    </span>
    <template v-else>
      <span :class="rank.src ? 'sr-only' : 'c-emblem__text'">{{ name }}</span>
      <span v-if="rank.src && rank.division" class="c-emblem__div" aria-hidden="true">{{ rank.division }}</span>
    </template>
  </span>
</template>
