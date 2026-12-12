<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { hue, initial } from "@sjtu-ow/shared/initial"
import { imageUrl } from "@sjtu-ow/shared/media"
import CPlay from "@sjtu-ow/ui/CPlay.vue"
import SLink from "./SLink.vue"
import { applyImageTone, toneAttr } from "../card-tone"
import { memberPlay, memberTags, type MemberCard } from "../member-domain"
import { teamScene } from "../team-domain"

const props = defineProps<{ member: MemberCard }>()
const image = computed(() => props.member.avatar_image_id || props.member.default_avatar_image_id)
const tags = computed(() => memberTags(props.member))
const toneKey = computed(() => toneAttr("mw", props.member.user_id))
const imgRef = ref<HTMLImageElement | null>(null)

function syncTone(): void {
  if (image.value) applyImageTone(imgRef.value, toneKey.value, "left")
}

onMounted(syncTone)
watch([image, toneKey], syncTone, { flush: "post" })
</script>

<template>
  <li :class="['c-mcard', 'c-mcard--wide', `c-tone-hue-${hue(member.user_id)}`]" :data-tone="toneKey" data-member>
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
    <span class="c-mcard__no font-numeric" data-member-number>{{ String(member.number).padStart(3, "0") }}</span>
    <div class="c-mcard__body">
      <SLink :to="'/members/' + member.user_id + '/'" class="c-mcard__name c-stretch">
        {{ member.nickname }}
      </SLink>
      <CPlay :profile="memberPlay(member)" />
      <div v-if="tags.length" class="c-mcard__tags">
        <span v-for="(tag, index) in tags.slice(0, 3)" :key="index" class="c-mcard__tag">{{ tag }}</span>
        <span v-if="tags.length > 3" class="c-mcard__more">+{{ tags.length - 3 }}</span>
      </div>
      <p v-else-if="member.motto" class="c-mcard__motto" :title="member.motto">“{{ member.motto }}”</p>
    </div>
  </li>
</template>
