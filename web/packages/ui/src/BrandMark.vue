<script setup lang="ts">
import crestUrl from "./brand-crest.svg"
</script>
<template>
  <a href="/" class="c-brand" aria-label="SJTU-OW 首页">
    <img class="c-brand__mark" :src="crestUrl" alt="" width="36" height="36" decoding="async">
    <span class="c-brand__name">SJTU-OW</span>
  </a>
</template>
