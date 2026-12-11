<script setup lang="ts">
import type { TournamentValues } from "../../pages/activities/form-schema"
import { keepSeconds, localMinute } from "../../pages/activities/domain"
import ActivityField from "./ActivityField.vue"
import MarkdownEditor from "../content/MarkdownEditor.vue"
import ImageField from "../content/ImageField.vue"

const props = defineProps<{
  values: TournamentValues
  committed: TournamentValues
  fields: Record<string, string[]>
  disabled: boolean
}>()
const emit = defineEmits<{
  change: [name: keyof TournamentValues, value: string | number | boolean | null, kind: "text" | "choice"]
  blur: []
}>()

function text(name: keyof TournamentValues, event: Event): void {
  if (!(event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement)) return
  emit("change", name, event.target.value, "text")
}

function check(name: "sjtu_only", event: Event): void {
  if (!(event.target instanceof HTMLInputElement)) return
  emit("change", name, event.target.checked, "choice")
}

function date(name: "starts_at" | "registration_opens_at" | "registration_closes_at", event: Event): void {
  if (!(event.target instanceof HTMLInputElement)) return
  emit("change", name, keepSeconds(event.target.value, props.committed[name]), "text")
}
</script>

<template>
  <fieldset class="b-fieldset" :disabled="disabled">
    <legend class="b-fieldset__legend">内容</legend>
    <ActivityField id="title" label="标题" :errors="fields.title" required v-slot="field">
      <input
        id="title"
        name="title"
        class="c-input"
        type="text"
        maxlength="100"
        :value="values.title"
        :aria-invalid="Boolean(fields.title?.length)"
        :aria-describedby="field.describedby"
        @input="text('title', $event)"
        @blur="emit('blur')"
      >
    </ActivityField>
    <ActivityField id="summary" label="简介" :errors="fields.summary" v-slot="field">
      <textarea
        id="summary"
        name="summary"
        class="c-input"
        rows="2"
        maxlength="300"
        :value="values.summary"
        :aria-invalid="Boolean(fields.summary?.length)"
        :aria-describedby="field.describedby"
        @input="text('summary', $event)"
        @blur="emit('blur')"
      />
    </ActivityField>
    <ActivityField id="description" label="活动说明" :errors="fields.description" v-slot="field">
      <MarkdownEditor
        id="description"
        name="description"
        label="活动说明"
        :model-value="values.description"
        :disabled="disabled"
        :describedby="field.describedby"
        :invalid="Boolean(fields.description?.length)"
        @update:model-value="emit('change', 'description', $event, 'text')"
        @blur="emit('blur')"
      />
    </ActivityField>
    <ActivityField id="cover" label="封面" :errors="fields.cover_image_id">
      <ImageField
        name="cover_image_id"
        label="封面"
        :model-value="values.cover_image_id"
        :disabled="disabled"
        @update:model-value="emit('change', 'cover_image_id', $event, 'choice')"
      />
    </ActivityField>
  </fieldset>

  <fieldset class="b-fieldset" :disabled="disabled">
    <legend class="b-fieldset__legend">时间</legend>
    <ActivityField id="starts_at" label="活动时间" :errors="fields.starts_at" v-slot="field">
      <input
        id="starts_at"
        name="starts_at"
        type="datetime-local"
        class="c-input"
        step="60"
        :value="localMinute(values.starts_at)"
        :aria-invalid="Boolean(fields.starts_at?.length)"
        :aria-describedby="field.describedby"
        @input="date('starts_at', $event)"
        @blur="emit('blur')"
      >
    </ActivityField>
    <ActivityField id="registration_opens_at" label="报名开始时间" :errors="fields.registration_opens_at" required v-slot="field">
      <input
        id="registration_opens_at"
        name="registration_opens_at"
        type="datetime-local"
        class="c-input"
        step="60"
        :value="localMinute(values.registration_opens_at)"
        :aria-invalid="Boolean(fields.registration_opens_at?.length)"
        :aria-describedby="field.describedby"
        @input="date('registration_opens_at', $event)"
        @blur="emit('blur')"
      >
    </ActivityField>
    <ActivityField id="registration_closes_at" label="报名截止时间" :errors="fields.registration_closes_at" required v-slot="field">
      <input
        id="registration_closes_at"
        name="registration_closes_at"
        type="datetime-local"
        class="c-input"
        step="60"
        :value="localMinute(values.registration_closes_at)"
        :aria-invalid="Boolean(fields.registration_closes_at?.length)"
        :aria-describedby="field.describedby"
        @input="date('registration_closes_at', $event)"
        @blur="emit('blur')"
      >
    </ActivityField>
  </fieldset>

  <fieldset class="b-fieldset" :disabled="disabled">
    <legend class="b-fieldset__legend">报名规则与通知</legend>
    <ActivityField id="sjtu_only" label="仅限交大" :errors="fields.sjtu_only" checkbox v-slot="field">
      <label class="c-check">
        <input
          id="sjtu_only"
          name="sjtu_only"
          type="checkbox"
          :checked="values.sjtu_only"
          :aria-describedby="field.describedby"
          :aria-invalid="Boolean(fields.sjtu_only?.length)"
          @change="check('sjtu_only', $event)"
        ><span>仅限交大</span>
      </label>
    </ActivityField>
    <ActivityField
      id="participant_contact"
      label="报名者联系方式"
      :errors="fields.participant_contact"
      help="仅已报名成员可见，也会写入活动邮件。"
      v-slot="field"
    >
      <input
        id="participant_contact"
        name="participant_contact"
        class="c-input"
        type="text"
        maxlength="100"
        :value="values.participant_contact"
        :aria-describedby="field.describedby"
        :aria-invalid="Boolean(fields.participant_contact?.length)"
        @input="text('participant_contact', $event)"
        @blur="emit('blur')"
      />
    </ActivityField>
  </fieldset>
</template>
