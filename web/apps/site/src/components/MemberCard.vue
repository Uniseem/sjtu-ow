<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { hue, initial } from "@sjtu-ow/shared/initial"
import { imageUrl } from "@sjtu-ow/shared/media"
import CPlay from "@sjtu-ow/ui/CPlay.vue"
import SLink from "./SLink.vue"
import { applyImageTone, toneAttr } from "../card-tone"
import { memberPlay, type MemberCard } from "../member-domain"
import { teamScene } from "../team-domain"

const props = defineProps<{ member: MemberCard; titles: string[] }>()
const image = computed(() => props.member.avatar_image_id || props.member.default_avatar_image_id)
const toneKey = computed(() => toneAttr("mp", props.member.user_id))
const imgRef = ref<HTMLImageElement | null>(null)

function syncTone(): void {
  if (image.value) applyImageTone(imgRef.value, toneKey.value, "bottom")
}

onMounted(syncTone)
watch([image, toneKey], syncTone, { flush: "post" })
</script>

<template>
  <li :class="['c-mcard', 'c-mcard--poster', `c-tone-hue-${hue(member.user_id)}`]" :data-tone="toneKey">
    <div class="c-mcard__media" aria-hidden="true">
      <img
        v-if="image"
        ref="imgRef"
        class="c-mcard__img"
        :src="imageUrl(image, 'fill-400x400')"
        alt=""
        loading="lazy"
      >
      <template v-else>
        <img class="c-mcard__img" :src="teamScene(member.user_id)" alt="" loading="lazy">
        <span class="c-mcard__initial">{{ initial(member.nickname) }}</span>
      </template>
    </div>
    <div class="c-mcard__wash" aria-hidden="true"></div>
    <div class="c-mcard__body">
      <div v-if="titles.length" class="c-mcard__tags">
        <span v-for="(title, index) in titles.slice(0, 3)" :key="index" class="c-mcard__tag">{{ title }}</span>
        <span v-if="titles.length > 3" class="c-mcard__more">+{{ titles.length - 3 }}</span>
      </div>
      <SLink :to="'/members/' + member.user_id + '/'" class="c-mcard__name c-stretch">
        {{ member.nickname }}
      </SLink>
      <p v-if="member.motto" class="c-mcard__motto" :title="member.motto">“{{ member.motto }}”</p>
      <CPlay :profile="memberPlay(member)" />
    </div>
  </li>
</template>
