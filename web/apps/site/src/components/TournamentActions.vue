<script setup lang="ts">
import { computed } from "vue"
import { deleteApiTournamentsIdSignup } from "@sjtu-ow/api"
import CProfileGaps from "@sjtu-ow/ui/CProfileGaps.vue"
import CMutationError from "@sjtu-ow/ui/CMutationError.vue"
import { useConfirm } from "@sjtu-ow/shared/confirm"
import SLink from "./SLink.vue"
import CStatus from "@sjtu-ow/ui/CStatus.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import { TEAM_ROLES } from "../team-domain"
import { useApi } from "../api"
import { useViewer } from "../viewer"
import { useMutation } from "../use-mutation"
import { type TournamentPage } from "../event-domain"
const props = defineProps<{ page: TournamentPage }>()
const emit = defineEmits<{ changed: [] }>()
const api = useApi()
const viewer = useViewer()
const confirm = useConfirm()
const tournament = computed(() => props.page.tournament)
const mine = computed(() => props.page.viewer.my_signup)
const roleLabels = computed(() => TEAM_ROLES.filter((role) => mine.value?.roles.includes(role.code)).map((role) => role.label).join(" / "))
const cancel = useMutation((_body: Record<string, never>, extras) => deleteApiTournamentsIdSignup(api, tournament.value?.id || 0, extras), () => emit("changed"))
function remove(): void { if (confirm("取消报名？")) void cancel.submit({}) }
</script>
<template>
  <div v-if="tournament" id="slot-tournament-actions" class="flex flex-wrap items-center justify-between gap-4">
    <template v-if="tournament.status === 'cancelled'"><p class="text-sm text-fg-2">活动已取消，不再接受报名。</p></template>
    <template v-else-if="!viewer.user">
      <template v-if="page.phase === 'open'">
        <div class="space-y-1">
          <h2 class="text-base font-bold text-fg">个人报名开放中</h2>
          <p class="text-xs text-fg-2">登录后选择绑定的游戏 ID 与可打位置即可报名，截止前可随时修改或取消。</p>
        </div>
        <a :href="'/accounts/login/?next=' + ('/tournaments/' + tournament.id + '/')" class="c-btn c-btn--primary shrink-0">登录后报名</a>
      </template>
      <span v-else class="text-sm text-fg-2">{{ page.phase_label }}</span>
    </template>
    <template v-else>
      <template v-if="mine">
        <div class="flex flex-wrap items-center gap-3">
          <CStatus kind="ok" label="已报名" />
          <span class="text-sm text-fg-2">{{ roleLabels }}</span>
        </div>
        <div v-if="page.viewer.registration_open" class="flex flex-wrap items-center gap-2">
          <SLink :to="'/tournaments/' + tournament.id + '/signup/'" class="c-btn c-btn--secondary c-btn--sm">修改</SLink>
          <form method="post" @submit.prevent="remove"><button type="submit" class="c-btn c-btn--danger c-btn--sm" :disabled="!cancel.canStart.value">取消报名</button></form>
        </div>
        <span v-else class="text-sm text-fg-2">报名已截止。</span>
      </template>
      <template v-else-if="!page.viewer.registration_open"><span class="text-sm text-fg-2">当前不在报名时间内。</span></template>
      <template v-else-if="page.viewer.individual_problems.length"><div class="c-notice c-notice--warn w-full max-w-2xl"><CIcon name="alert" /><div class="c-notice__body"><ul class="list-[square] pl-5"><li v-for="(problem, index) in page.viewer.individual_problems" :key="index">{{ problem }}</li></ul><CProfileGaps :gaps="viewer.user?.profile_gaps ?? []" /></div></div></template>
      <template v-else>
        <div class="space-y-1">
          <h2 class="text-base font-bold text-fg">个人报名开放中</h2>
          <p class="text-xs text-fg-2">选择绑定的游戏 ID 与可打位置即可报名，截止前可随时修改或取消。</p>
        </div>
        <SLink :to="'/tournaments/' + tournament.id + '/signup/'" class="c-btn c-btn--primary shrink-0">立即报名</SLink>
      </template>
    </template>
    <p v-if="page.viewer.participant_contact" class="w-full text-sm text-fg-2" data-participant-contact>报名者联系方式：<span class="font-code text-fg">{{ page.viewer.participant_contact }}</span></p>
    <CMutationError :message="cancel.message.value" :uncertain="cancel.uncertain.value" :pending="cancel.pending.value" @retry="cancel.retry" />
  </div>
</template>
