<script setup lang="ts">
import { computed } from "vue"
import CIcon from "./CIcon.vue"
import type { SaveState } from "@sjtu-ow/shared/autosave"

const props = withDefaults(defineProps<{
  state: SaveState
  message?: string
  dirty?: boolean
  pending?: boolean
  loginRequired?: boolean
  loginHref?: string
  idleMessage?: string
  bare?: boolean
}>(), {
  message: "",
  dirty: false,
  pending: false,
  loginRequired: false,
  loginHref: "/accounts/login/",
  idleMessage: "",
  bare: false,
})

defineEmits<{ retry: [] }>()

const displayText = computed(() => {
  if (props.pending || props.state === "saving") return "正在自动保存…"
  if (props.state === "saved" && !props.dirty) {
    return !props.message || props.message === "已保存" ? "已自动保存" : props.message
  }
  if (props.dirty && props.state === "idle") {
    return !props.message || props.message === "尚未保存" ? "待保存（停顿 0.7 秒自动保存）" : props.message
  }
  return props.message || (props.dirty ? "待保存（停顿 0.7 秒自动保存）" : props.idleMessage)
})

const visible = computed(() => Boolean(props.pending || props.message || props.dirty || props.idleMessage || props.loginRequired))
</script>

<template>
  <template v-if="bare">
    <p
      class="c-autosave"
      :data-state="pending ? 'saving' : (dirty && state === 'saved' ? 'idle' : state)"
      data-autosave-status
      role="status"
      aria-live="polite"
      aria-atomic="true"
      :hidden="!visible"
    >
      <CIcon v-if="state === 'failed' || state === 'partial'" name="alert" />
      <CIcon v-else-if="state === 'saved' && !dirty && !pending" name="check-circle" />
      <span v-else-if="pending || state === 'saving' || dirty" :class="['c-autosave__dot', { 'is-saving': pending || state === 'saving' }]" aria-hidden="true"></span>
      <span>{{ displayText }}</span>
      <a v-if="loginRequired" :href="loginHref" target="_blank" rel="noopener" class="c-link">重新登录</a>
    </p>
    <button v-if="dirty && !pending && (state === 'failed' || state === 'partial')" type="button" class="c-btn c-btn--quiet c-btn--sm" @click="$emit('retry')">重新保存</button>
  </template>
  <div v-else class="c-formbar" :hidden="!visible">
    <p
      class="c-autosave"
      :data-state="pending ? 'saving' : (dirty && state === 'saved' ? 'idle' : state)"
      data-autosave-status
      role="status"
      aria-live="polite"
      aria-atomic="true"
    >
      <CIcon v-if="state === 'failed' || state === 'partial'" name="alert" />
      <CIcon v-else-if="state === 'saved' && !dirty && !pending" name="check-circle" />
      <span v-else-if="pending || state === 'saving' || dirty" :class="['c-autosave__dot', { 'is-saving': pending || state === 'saving' }]" aria-hidden="true"></span>
      <span>{{ displayText }}</span>
      <a
        v-if="loginRequired"
        :href="loginHref"
        target="_blank"
        rel="noopener"
        class="c-link"
      >重新登录</a>
    </p>
    <button
      v-if="dirty && !pending && (state === 'failed' || state === 'partial')"
      type="button"
      class="c-btn c-btn--quiet c-btn--sm"
      @click="$emit('retry')"
    >重新保存</button>
  </div>
</template>
