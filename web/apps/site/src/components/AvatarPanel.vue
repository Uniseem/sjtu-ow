<script setup lang="ts">
import { onMounted, onUnmounted, ref } from "vue"
import { deleteApiMeAvatar, postApiMeAvatar, ApiError } from "@sjtu-ow/api"
import CAvatar from "@sjtu-ow/ui/CAvatar.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import CMutationError from "@sjtu-ow/ui/CMutationError.vue"
import { useConfirm } from "@sjtu-ow/shared/confirm"
import type { AvatarPerson } from "@sjtu-ow/ui/types"
import type { PersonalProfile } from "../pending-api"
import { useApi } from "../api"
import { toast } from "../toasts"
import { useMutation } from "../use-mutation"
import { avatarDataURL } from "../upload"

defineProps<{ profile: PersonalProfile; person: AvatarPerson }>()
const emit = defineEmits<{ changed: [image: number | null] }>()
const api = useApi()
const confirm = useConfirm()
const fileInput = ref<HTMLInputElement | null>(null)
const reading = ref(false)
const fileMessage = ref("")
const notice = ref("")
const enhanced = ref(false)
onMounted(() => { enhanced.value = true })
let reader: AbortController | null = null

const upload = useMutation(
  (body: { file_name: string; data_url: string }, extras) => postApiMeAvatar(api, body, extras),
  (result) => {
    if (!result.image) throw new ApiError(0, "invalid_image_response", "头像上传结果无效，请重新打开页面确认。")
    emit("changed", result.image.id)
    notice.value = "头像已更新。"
    toast("头像已更新", "success", "avatar")
    if (fileInput.value) fileInput.value.value = ""
  },
)

const remove = useMutation(
  (_body: Record<string, never>, extras) => deleteApiMeAvatar(api, extras),
  () => {
    emit("changed", null)
    notice.value = "已恢复默认英雄头像。"
    toast("已恢复默认头像", "info", "avatar")
  },
)

async function choose(): Promise<void> {
  if (reading.value || upload.pending.value || remove.pending.value || upload.uncertain.value) return
  const file = fileInput.value?.files?.[0]
  if (!file) return
  reading.value = true
  fileMessage.value = ""
  notice.value = ""
  reader = new AbortController()
  try {
    const data_url = await avatarDataURL(file, reader.signal)
    await upload.submit({ file_name: file.name, data_url })
  } catch (error) {
    if (error instanceof DOMException && error.name === "AbortError") return
    fileMessage.value = error instanceof Error ? error.message : "无法读取这张图片。"
  } finally {
    reading.value = false
    reader = null
  }
}

function removeAvatar(): void {
  if (!confirm("改用默认头像？你上传的自定义头像会被删除。")) return
  notice.value = ""
  void remove.submit({})
}

onUnmounted(() => reader?.abort())
</script>

<template>
  <section class="c-me-card" aria-labelledby="me-avatar">
    <SectionHead title="头像" heading-id="me-avatar" />
    <div class="c-avatar-panel">
      <div class="c-avatar-panel__preview">
        <CAvatar :person="person" size="lg" plain />
      </div>
      <div class="c-avatar-panel__body">
        <p class="text-sm text-fg-2">
          {{ profile.avatar_image_id ? "当前使用你上传的自定义头像，全站顶栏、名片与个人主页同步生效。" : "当前使用系统分配的守望先锋英雄头像，也可随时上传自定义图片。" }}
        </p>
        <p v-if="profile.avatar_turned_down" class="text-sm text-warn" role="status">
          上次上传的头像{{ profile.avatar_turned_down.status === 'taken_down' ? '被管理员撤下了' : '没有通过审核' }}，原因：{{ profile.avatar_turned_down.reason_display }}<template v-if="profile.avatar_turned_down.note">（{{ profile.avatar_turned_down.note }}）</template>。可以换一张再传。
        </p>
        <div v-if="profile.avatar_can_upload !== false" class="flex flex-col gap-3">
          <form
            method="post"
            action="/me/avatar/upload/"
            enctype="multipart/form-data"
            class="flex flex-wrap items-center gap-3"
            data-autosubmit-file
            :aria-busy="reading || upload.pending.value || undefined"
            @submit.prevent="choose"
          >
            <label
              for="id_avatar_file"
              :class="['c-btn', profile.avatar_image_id ? 'c-btn--secondary' : 'c-btn--primary', { 'opacity-60 pointer-events-none': reading || upload.pending.value || upload.uncertain.value || remove.pending.value }]"
            >
              <CIcon name="upload" />{{ reading || upload.pending.value ? "正在上传…" : (profile.avatar_image_id ? "更换头像" : "上传自定义头像") }}
            </label>
            <input
              id="id_avatar_file"
              ref="fileInput"
              type="file"
              name="file"
              class="sr-only"
              accept="image/jpeg,image/png,image/webp"
              aria-describedby="id_avatar_file_helptext"
              :disabled="reading || upload.pending.value || upload.uncertain.value || remove.pending.value"
              @change="choose"
            >
            <button
              v-if="profile.avatar_image_id"
              type="button"
              class="c-btn c-btn--secondary"
              :disabled="reading || upload.pending.value || remove.pending.value || remove.uncertain.value"
              @click="removeAvatar"
            >改用默认头像</button>
            <div class="c-formbar" :hidden="enhanced">
              <button type="submit" class="c-btn c-btn--primary" data-autosave-button :hidden="enhanced" :disabled="reading || !upload.canStart.value">上传</button>
            </div>
          </form>
          <p id="id_avatar_file_helptext" class="text-xs text-fg-3">支持 JPG、PNG 或 WebP，不超过 5 MB（至少 128×128），自动居中裁为正方形。</p>
          <p
            v-for="(err, idx) in (fileMessage ? [fileMessage] : (upload.fields.value.file ?? []))"
            :key="idx"
            class="c-field__error"
            role="alert"
          >{{ err }}</p>
          <p v-if="reading || upload.pending.value" class="c-autosave" data-autosubmit-status role="status">
            <span class="c-autosave__dot is-saving" aria-hidden="true"></span><span>正在上传并生成头像…</span>
          </p>
          <CMutationError
            :message="upload.message.value"
            :uncertain="upload.uncertain.value"
            :pending="upload.pending.value"
            @retry="upload.retry"
          />
        </div>
        <p v-else class="text-sm text-fg-2">{{ profile.avatar_denied || '你暂时无法使用此功能，如有疑问请联系管理员。' }}</p>
        <CMutationError
          :message="remove.message.value"
          :uncertain="remove.uncertain.value"
          :pending="remove.pending.value"
          @retry="remove.retry"
        />
        <p v-if="notice" class="c-autosave" data-state="saved" role="status"><CIcon name="check-circle" /><span>{{ notice }}</span></p>
      </div>
    </div>
  </section>
</template>
