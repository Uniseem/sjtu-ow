<script setup lang="ts">
import { computed } from "vue"
import CField from "@sjtu-ow/ui/CField.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import type { ProfileValues } from "../pending-api"
import { PLAY_ROLES, joinRoles, parseRoles } from "../personal"

const props = defineProps<{
  values: ProfileValues
  fields: Record<string, string[]>
  disabled?: boolean
}>()

const emit = defineEmits<{
  text: [name: "nickname" | "motto", value: string]
  choice: [changes: Partial<ProfileValues>]
  blur: []
}>()

const selectedRoles = computed(() => {
  const set = new Set(parseRoles(props.values.flex_roles))
  if (props.values.main_role) set.add(props.values.main_role)
  return set
})

const isAllRoles = computed(() => selectedRoles.value.size === PLAY_ROLES.length)

function input(event: Event): string {
  return (event.target as HTMLInputElement).value
}

function toggleRole(role: string, event: Event): void {
  const checked = (event.target as HTMLInputElement).checked
  const next = new Set(selectedRoles.value)
  if (checked) next.add(role)
  else next.delete(role)
  emit("choice", { main_role: "", flex_roles: joinRoles([...next]) })
}
</script>

<template>
  <CField label="昵称" input-id="id_nickname" required :errors="fields.nickname">
    <input
      id="id_nickname"
      :value="values.nickname"
      name="nickname"
      type="text"
      autocomplete="nickname"
      minlength="2"
      maxlength="16"
      required
      :disabled="disabled"
      @input="emit('text', 'nickname', input($event))"
      @blur="emit('blur')"
    >
  </CField>
  <CField label="是否来自上海交通大学" kind="group" required :errors="fields.is_sjtu">
    <div id="id_is_sjtu" class="flex flex-wrap gap-4">
      <label for="id_is_sjtu_0" class="c-check">
        <input
          id="id_is_sjtu_0"
          type="radio"
          name="is_sjtu"
          value="true"
          :checked="values.is_sjtu"
          :disabled="disabled"
          @change="emit('choice', { is_sjtu: true })"
        >
        <span>是</span>
      </label>
      <label for="id_is_sjtu_1" class="c-check">
        <input
          id="id_is_sjtu_1"
          type="radio"
          name="is_sjtu"
          value="false"
          :checked="!values.is_sjtu"
          :disabled="disabled"
          @change="emit('choice', { is_sjtu: false })"
        >
        <span>否</span>
      </label>
    </div>
  </CField>
  <CField label="个人宣言" input-id="id_motto" :errors="fields.motto">
    <input
      id="id_motto"
      :value="values.motto"
      name="motto"
      type="text"
      maxlength="30"
      placeholder="最多 30 字"
      :disabled="disabled"
      @input="emit('text', 'motto', input($event))"
      @blur="emit('blur')"
    >
  </CField>
  <CField label="常用位置" kind="group" :errors="fields.flex_roles || fields.main_role">
    <div id="id_flex_roles" class="c-choices">
      <label v-for="(role, index) in PLAY_ROLES" :key="role.value" :for="'id_flex_roles_' + index" class="c-choice">
        <input
          :id="'id_flex_roles_' + index"
          type="checkbox"
          name="flex_roles"
          :value="role.value"
          :checked="selectedRoles.has(role.value)"
          :disabled="disabled"
          @change="toggleRole(role.value, $event)"
        >
        <CIcon :name="`role-${role.value}`" class="size-4" />
        <span>{{ role.label }}</span>
      </label>
    </div>
    <template v-if="isAllRoles" #help>已选全部位置，对外显示为「全能」。</template>
  </CField>
  <CField
    label="公开展示我的段位"
    kind="checkbox"
    input-id="id_show_rank"
    :errors="fields.show_rank"
  >
    <input
      id="id_show_rank"
      type="checkbox"
      name="show_rank"
      :checked="values.show_rank"
      :disabled="disabled"
      @change="emit('choice', { show_rank: ($event.target as HTMLInputElement).checked })"
    >
  </CField>
  <CField
    label="公开展示我的联系方式"
    kind="checkbox"
    input-id="id_show_contacts"
    :errors="fields.show_contacts"
  >
    <input
      id="id_show_contacts"
      type="checkbox"
      name="show_contacts"
      :checked="values.show_contacts"
      :disabled="disabled"
      @change="emit('choice', { show_contacts: ($event.target as HTMLInputElement).checked })"
    >
  </CField>
</template>
