<script setup lang="ts">
import CField from "./CField.vue"
withDefaults(defineProps<{ fresh?: boolean; errors?: Record<string, string[]> }>(), { errors: () => ({}) })
const password = defineModel<string>("password", { default: "" })
const confirmation = defineModel<string>("confirmation", { default: "" })
</script>
<template>
  <CField :label="fresh ? '密码' : '新密码'" input-id="id_password1" required :errors="errors.password">
    <input id="id_password1" v-model="password" type="password" name="password1" autocomplete="new-password" required aria-describedby="id_password1_helptext">
    <template #help><span id="id_password1_helptext">至少 8 位，不能为纯数字、常见密码或与邮箱、昵称相近。</span></template>
  </CField>
  <CField :label="fresh ? '确认密码' : '确认新密码'" input-id="id_password2" required :errors="errors.confirm_password">
    <input id="id_password2" v-model="confirmation" type="password" name="password2" autocomplete="new-password" required>
  </CField>
</template>
