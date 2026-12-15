<script lang="ts">
import type { LoadCtx } from "../router"
import { getIndividualForm } from "../registration-form"
import { requireTournament as loadedTournament } from "../event-domain"
export async function load(ctx:LoadCtx){const form=await getIndividualForm(ctx.api,ctx.params.id);return{title:"个人报名 · "+loadedTournament(form.tournament).title,form}}
</script>
<script setup lang="ts">
import { computed,inject,ref,watch } from "vue"
import { useRouter } from "vue-router"
import { useHead } from "@unhead/vue"
import { postApiTournamentsIdSignup } from "@sjtu-ow/api"
import CProfileGaps from "@sjtu-ow/ui/CProfileGaps.vue"
import { useViewer } from "../viewer"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import SLink from "../components/SLink.vue"
import CField from "@sjtu-ow/ui/CField.vue"
import CMutationError from "@sjtu-ow/ui/CMutationError.vue"
import { TEAM_ROLES } from "../team-domain"
import { requireTournament } from "../event-domain"
import { requirePageData } from "../personal"
import { useApi } from "../api"
import { useMutation } from "../use-mutation"
import type { IndividualForm } from "../registration-form"
const viewer=useViewer()
const data=requirePageData(inject<{form:IndividualForm}>("page-data"))
const form=computed(()=>data.form)
const tournament=computed(()=>requireTournament(form.value.tournament))
const defaultAccountId=(list:IndividualForm["game_accounts"],existing?:number|null)=>{if(existing)return existing;const full=list.find(g=>/#\d{1,8}$/.test(g.battletag.trim()));return full?.id||list[0]?.id||null}
const account=ref<number|null>(defaultAccountId(form.value.game_accounts,form.value.my_signup?.game_account_id))
const roles=ref<string[]>(form.value.my_signup?.roles||[])
const api=useApi()
const router=useRouter()
const signup=useMutation((body:{game_account_id?:number;roles:string[]},extras)=>postApiTournamentsIdSignup(api,tournament.value.id,body,extras),()=>void router.replace("/tournaments/"+tournament.value.id+"/"))
watch(()=>data.form,next=>{account.value=defaultAccountId(next.game_accounts,next.my_signup?.game_account_id);roles.value=next.my_signup?.roles||[];signup.clear()})
useHead(computed(()=>({title:"个人报名 · "+tournament.value.title+" · SJTU-OW",meta:[{name:"robots",content:"noindex"}]})))
function submit():void{if(!form.value.can_submit||!roles.value.length)return;if(form.value.game_accounts.length&&!account.value)return;void signup.submit({...(account.value?{game_account_id:account.value}:{}),roles:[...roles.value]})}
</script>
<template>
  <main id="main" class="flex-1">
    <header class="c-pagehead"><div class="l-container l-container--narrow"><nav class="c-crumbs" aria-label="位置"><a href="/">首页</a><span class="c-crumbs__sep">/</span><a href="/tournaments/">活动</a><span class="c-crumbs__sep">/</span><a :href="'/tournaments/' + tournament.id + '/'">{{ tournament.title }}</a><span class="c-crumbs__sep">/</span><span>活动报名</span></nav><h1>活动报名</h1></div></header>
    <div class="c-curtain"><div class="l-container l-container--narrow pt-8 pb-16 lg:pb-24"><div class="flex max-w-2xl flex-col gap-8">
      <div v-if="form.problems.length" class="c-notice c-notice--error" role="alert"><CIcon name="x-circle" /><div class="c-notice__body"><ul class="list-[square] pl-5"><li v-for="(problem,index) in form.problems" :key="index">{{ problem }}</li></ul><CProfileGaps :gaps="viewer.user?.profile_gaps ?? []" /></div></div>
      <div v-if="!form.game_accounts.length && !form.can_submit" class="c-notice c-notice--info"><CIcon name="info" /><p class="c-notice__body">报名活动需至少绑定一个含 <span class="font-code">#数字</span> 后缀的完整游戏 ID，或填写至少一种联系方式。<a href="/me/#game-accounts" class="c-link">去完善资料</a></p></div>
      <form v-else method="post" class="c-form" :aria-busy="signup.pending.value||undefined" @submit.prevent="submit">
        <CMutationError :message="signup.message.value" :uncertain="signup.uncertain.value" :pending="signup.pending.value" @retry="signup.retry" />
        <div v-if="form.game_accounts.length" class="c-step"><CField label="游戏 ID" input-id="signup-account" :errors="signup.fields.value.game_account_id" required><select id="signup-account" v-model="account" name="game_account" required :disabled="!signup.canStart.value"><option v-for="game in form.game_accounts" :key="game.id" :value="game.id">{{ game.battletag }}</option></select></CField></div>
        <div v-else class="c-notice c-notice--info"><CIcon name="info" /><p class="c-notice__body">当前未绑定游戏 ID，将使用你已填写的联系方式报名；你也可以先<a href="/me/#game-accounts" class="c-link">去绑定游戏 ID</a>。</p></div>
        <div class="c-step"><div class="c-step__head"><h2 class="text-lg">可打位置</h2></div><fieldset class="c-choices" :disabled="!signup.canStart.value"><legend class="sr-only">能打的位置</legend><label v-for="role in TEAM_ROLES" :key="role.code" class="c-choice"><input v-model="roles" type="checkbox" name="roles" :value="role.code"><span :class="['c-roleicon', `c-roleicon--${role.code}`]" aria-hidden="true"></span><span>{{ role.label }}</span></label></fieldset><p v-for="(error,index) in signup.fields.value.roles" :key="index" class="c-field__error">{{ error }}</p></div>
        <div class="c-formbar"><button type="submit" class="c-btn c-btn--primary" :disabled="!form.can_submit||!signup.canStart.value||(form.game_accounts.length>0&&!account)||!roles.length">{{ form.my_signup?'保存修改':'提交报名' }}</button><SLink :to="'/tournaments/'+tournament.id+'/'" class="c-btn c-btn--quiet">返回活动</SLink></div>
      </form>
    </div></div></div>
  </main>
</template>
