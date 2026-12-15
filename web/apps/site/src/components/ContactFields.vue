<script setup lang="ts">
import { computed } from "vue"
import CField from "@sjtu-ow/ui/CField.vue"
import { CONTACT_TYPES } from "../personal"
import type { ContactValues } from "../pending-api"

const props = withDefaults(defineProps<{
  values: ContactValues
  fields: Record<string, string[]>
  disabled?: boolean
  prefix?: string
}>(), { disabled: false, prefix: "id" })

defineEmits<{
  type: [value: string]
  value: [value: string]
  blur: []
}>()

const valuePlaceholder = computed(() => {
  switch (props.values.type) {
    case "qq":
      return "请输入 QQ 号（联系方式整体非必填）"
    case "wechat":
      return "请输入微信号（联系方式整体非必填）"
    case "phone":
      return "请输入手机号（联系方式整体非必填）"
    default:
      return "请输入对应账号或联络方式（联系方式整体非必填）"
  }
})
</script>

<template>
  <CField label="类型" :input-id="prefix + '_type'" required :errors="fields.type">
    <select
      :id="prefix + '_type'"
      :value="values.type"
      name="type"
      required
      :disabled="disabled"
      @change="$emit('type', ($event.target as HTMLSelectElement).value)"
    >
      <option v-if="!values.type" value="" disabled selected>请选择类型</option>
      <option v-for="type in CONTACT_TYPES" :key="type.value" :value="type.value" :selected="values.type === type.value">{{ type.label }}</option>
    </select>
  </CField>
  <CField label="内容" :input-id="prefix + '_value'" required :errors="fields.value">
    <input
      :id="prefix + '_value'"
      :value="values.value"
      type="text"
      name="value"
      maxlength="64"
      :placeholder="valuePlaceholder"
      required
      :disabled="disabled"
      @input="$emit('value', ($event.target as HTMLInputElement).value)"
      @blur="$emit('blur')"
    >
  </CField>
</template>
