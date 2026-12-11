<script setup lang="ts">
import { computed } from "vue"
import CField from "@sjtu-ow/ui/CField.vue"
import { PLAY_ROLES, parseRank, rankChoices, rankValue } from "../personal"
import type { GameValues } from "../pending-api"

const props = withDefaults(defineProps<{
  battletag: string
  values: GameValues
  fields: Record<string, string[]>
  editing?: boolean
  disabled?: boolean
  prefix?: string
}>(), { editing: false, disabled: false, prefix: "id" })

const emit = defineEmits<{
  battletag: [value: string]
  rank: [name: keyof GameValues, value: number | null]
  blur: []
}>()

const choices = rankChoices()
const rankFields = {
  tank: "rank_tank",
  damage: "rank_damage",
  support: "rank_support",
} as const

const parsed = computed(() => {
  const hash = props.battletag.indexOf("#")
  if (hash < 0) return { name: props.battletag, suffix: "" }
  return { name: props.battletag.slice(0, hash), suffix: props.battletag.slice(hash + 1) }
})

function combine(name: string, suffix: string): string {
  const cleanName = name.replace(/#/g, "").trim()
  const cleanSuffix = suffix.replace(/[^0-9]/g, "")
  return cleanSuffix ? `${cleanName}#${cleanSuffix}` : cleanName
}

function onNameInput(event: Event): void {
  const name = (event.target as HTMLInputElement).value
  emit("battletag", combine(name, parsed.value.suffix))
}

function onSuffixInput(event: Event): void {
  const suffix = (event.target as HTMLInputElement).value
  emit("battletag", combine(parsed.value.name, suffix))
}

function rankInput(event: Event): number | null {
  return parseRank((event.target as HTMLSelectElement).value)
}
</script>

<template>
  <CField label="游戏 ID" :input-id="prefix + '_battletag'" required :errors="fields.battletag">
    <input
      :id="prefix + '_battletag'"
      :value="parsed.name"
      type="text"
      name="battletag"
      class="font-code"
      autocomplete="off"
      spellcheck="false"
      placeholder="例如 Genji"
      maxlength="24"
      required
      :disabled="disabled"
      @input="onNameInput"
      @blur="emit('blur')"
    >
  </CField>
  <CField label="战网后缀（可选）" :input-id="prefix + '_battletag_suffix'">
    <input
      :id="prefix + '_battletag_suffix'"
      :value="parsed.suffix"
      type="text"
      name="battletag_suffix"
      class="font-code"
      inputmode="numeric"
      autocomplete="off"
      spellcheck="false"
      placeholder="例如 51234"
      maxlength="8"
      :disabled="disabled"
      @input="onSuffixInput"
      @blur="emit('blur')"
    >
  </CField>
  <CField
    v-for="role in PLAY_ROLES"
    :key="role.value"
    :label="role.label + '段位（可选）'"
    :input-id="prefix + '_' + rankFields[role.value]"
    :errors="fields[rankFields[role.value]]"
  >
    <select
      :id="prefix + '_' + rankFields[role.value]"
      :name="rankFields[role.value]"
      :value="rankValue(values[rankFields[role.value]])"
      :disabled="disabled"
      @change="emit('rank', rankFields[role.value], rankInput($event))"
    >
      <option v-for="choice in choices" :key="choice.value" :value="choice.value">{{ choice.label }}</option>
    </select>
  </CField>
</template>
