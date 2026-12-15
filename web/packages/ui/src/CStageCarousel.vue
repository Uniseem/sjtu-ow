<script setup lang="ts">
// The pictures behind a stage head: one banner at a time, each one coming
// into focus (blur to sharp, large to size) and leaving before the next.
// Pure CSS timing, so the server renders the same markup the browser shows.
withDefaults(defineProps<{ slides: string[]; width?: number; height?: number }>(), { width: 1200, height: 351 })
</script>

<template>
  <div class="c-stage-carousel" aria-hidden="true">
    <img v-for="src in slides" :key="src" class="c-stage-carousel__slide" :src="src" alt="" :width="width" :height="height">
  </div>
</template>
