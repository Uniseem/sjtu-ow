<script setup lang="ts">
import { computed, onMounted, ref, watch } from "vue"
import { hue } from "@sjtu-ow/shared/initial"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import CPlay from "@sjtu-ow/ui/CPlay.vue"
import SLink from "./SLink.vue"
import { applyImageTone, toneAttr } from "../card-tone"
import { memberPlay, memberTags, type MemberCard } from "../member-domain"

const props = defineProps<{ member: MemberCard }>()
const avatarSrc = computed(() => {
  const uploaded = props.member.avatar_image_id || props.member.default_avatar_image_id
  return uploaded ? imageUrl(uploaded, "fill-400x400") : heroAvatarPlaceholder(props.member.user_id)
})
const tags = computed(() => memberTags(props.member))
const toneKey = computed(() => toneAttr("mw", props.member.user_id))
const imgRef = ref<HTMLImageElement | null>(null)

function syncTone(): void {
  applyImageTone(imgRef.value, toneKey.value, "all")
}

onMounted(syncTone)
watch([avatarSrc, toneKey], syncTone, { flush: "post" })
</script>

<template>
  <li :class="['c-mcard', 'c-mcard--wide', `c-tone-hue-${hue(member.user_id)}`]" :data-tone="toneKey" data-member>
    <div class="c-mcard__media" aria-hidden="true">
      <img
        ref="imgRef"
        class="c-mcard__img"
        :src="avatarSrc"
        alt=""
        loading="lazy"
      >
    </div>
    <div class="c-mcard__wash" aria-hidden="true"></div>
    <span class="c-mcard__no font-numeric" data-member-number>#{{ String(member.number).padStart(3, "0") }}</span>
    <div class="c-mcard__body">
      <div class="flex flex-col gap-2 min-w-0">
        <div class="flex flex-wrap items-center gap-2 min-w-0">
          <SLink :to="'/members/' + member.user_id + '/'" class="c-mcard__name c-stretch">
            {{ member.nickname }}
          </SLink>
          <span v-for="(tag, index) in tags.slice(0, 2)" :key="index" class="c-mcard__tag">{{ tag }}</span>
          <span v-if="tags.length > 2" class="c-mcard__more">+{{ tags.length - 2 }}</span>
        </div>
        <CPlay :profile="memberPlay(member)" />
      </div>
      <p v-if="member.motto" class="c-mcard__motto mt-3" :title="member.motto">“{{ member.motto }}”</p>
    </div>
  </li>
</template>
