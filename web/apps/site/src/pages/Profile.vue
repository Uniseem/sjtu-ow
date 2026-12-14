<script lang="ts">
import type { LoadCtx } from "../router"
import { loadPersonal } from "../personal"

export function load(ctx: LoadCtx) {
  return loadPersonal(ctx, "个人资料")
}
</script>

<script setup lang="ts">
import { computed, inject, onMounted, reactive, ref } from "vue"
import { useHead } from "@unhead/vue"
import { deleteApiMeContactsId, deleteApiMeGameAccountsId } from "@sjtu-ow/api"
import { useConfirm } from "@sjtu-ow/shared/confirm"
import SectionHead from "@sjtu-ow/ui/SectionHead.vue"
import CIcon from "@sjtu-ow/ui/CIcon.vue"
import CAutosave from "@sjtu-ow/ui/CAutosave.vue"
import CEmpty from "@sjtu-ow/ui/CEmpty.vue"
import CMutationError from "@sjtu-ow/ui/CMutationError.vue"
import PersonalLayout from "../components/PersonalLayout.vue"
import ProfileFields from "../components/ProfileFields.vue"
import AvatarPanel from "../components/AvatarPanel.vue"
import NamecardPicker from "../components/NamecardPicker.vue"
import GameAccountCard from "../components/GameAccountCard.vue"
import GameAccountCreate from "../components/GameAccountCreate.vue"
import GameAccountEditor from "../components/GameAccountEditor.vue"
import ContactCreate from "../components/ContactCreate.vue"
import ContactEditor from "../components/ContactEditor.vue"
import { imageUrl } from "@sjtu-ow/shared/media"
import { heroAvatarPlaceholder } from "@sjtu-ow/shared/pictures"
import { useApi } from "../api"
import { useAutosave } from "../use-autosave"
import { useMutation } from "../use-mutation"
import { CONTACT_TYPES, profileValues, readProfileCurrent, requirePageData, usePersonalUser } from "../personal"
import type { PersonalPageData } from "../personal"
import { getPersonalProfile, patchPersonalProfile, validVersion, type Contact, type GameAccount } from "../pending-api"

const data = requirePageData(inject<PersonalPageData>("page-data"))
const profile = reactive({ ...data.profile })
const api = useApi()
const confirm = useConfirm()
const user = usePersonalUser(profile)
const save = useAutosave({
  initial: profileValues(profile),
  together: [["main_role", "flex_roles"]],
  version: validVersion(profile.version) ? profile.version : 0,
  available: () => validVersion(profile.version),
  readCurrent: readProfileCurrent,
  transport: (body, key, signal) => patchPersonalProfile(api, body, { key, signal, unauthorized: "throw" }),
})
const person = computed(() => ({
  ...user,
  nickname: save.values.value.nickname,
  avatar_image_id: profile.avatar_image_id,
}))
// The face on the name card preview: the uploaded avatar or the pool's.
const cardFace = computed(() => {
  const face = profile.avatar_image_id || profile.default_avatar_image_id
  return face ? imageUrl(face, "fill-288x288") : heroAvatarPlaceholder(profile.id)
})
const enhanced = ref(false)
onMounted(() => { enhanced.value = true })
const loginHref = "/accounts/login/?next=" + encodeURIComponent("/me/")

const editingGameId = ref<number | null>(null)
const addingGame = ref(false)
const deletingGameId = ref<number | null>(null)
const removeGame = useMutation(
  (id: number, extras) => deleteApiMeGameAccountsId(api, id, extras),
  () => {
    profile.game_accounts = profile.game_accounts.filter((item) => item.id !== deletingGameId.value)
    if (editingGameId.value === deletingGameId.value) editingGameId.value = null
  },
)

const editingContactId = ref<number | null>(null)
const addingContact = ref(false)
const deletingContactId = ref<number | null>(null)
const removeContact = useMutation(
  (id: number, extras) => deleteApiMeContactsId(api, id, extras),
  () => {
    profile.contacts = profile.contacts.filter((item) => item.id !== deletingContactId.value)
    if (editingContactId.value === deletingContactId.value) editingContactId.value = null
  },
)

const contactLabels: Record<string, string> = Object.fromEntries(CONTACT_TYPES.map((t) => [t.value, t.label]))

useHead({ title: "个人资料 · SJTU-OW", meta: [{ name: "robots", content: "noindex" }] })

function avatarChanged(image: number | null): void {
  profile.avatar_image_id = image
}

function choose(changes: Partial<ReturnType<typeof profileValues>>): void {
  save.setMany(changes, "choice")
}

async function refreshProfile(): Promise<void> {
  try {
    const fresh = await getPersonalProfile(api)
    profile.game_accounts = fresh.game_accounts
    profile.contacts = fresh.contacts
    profile.profile_gaps = fresh.profile_gaps
  } catch {
    // Keep local state if background refresh fails.
  }
}

function onGameCreated(account: GameAccount): void {
  profile.game_accounts = [...profile.game_accounts, account]
  addingGame.value = false
  void refreshProfile()
}

function onGameDone(): void {
  editingGameId.value = null
  void refreshProfile()
}

function deleteGame(id: number): void {
  if (!removeGame.canStart.value || !confirm("删除这个游戏 ID？")) return
  deletingGameId.value = id
  void removeGame.submit(id)
}

function onContactCreated(contact: Contact): void {
  profile.contacts = [...profile.contacts, contact]
  addingContact.value = false
  void refreshProfile()
}

function onContactDone(): void {
  editingContactId.value = null
  void refreshProfile()
}

function deleteContact(id: number): void {
  if (!removeContact.canStart.value || !confirm("删除这条联系方式？")) return
  deletingContactId.value = id
  void removeContact.submit(id)
}
</script>

<template>
  <PersonalLayout title="个人资料" current="/me/" :profile="profile" :user="person">
    <AvatarPanel :profile="profile" :person="person" @changed="avatarChanged" />

    <section aria-labelledby="me-basic">
      <SectionHead title="基本资料" heading-id="me-basic" />
      <form
        method="post"
        action="/me/"
        class="c-form max-w-xl"
        data-autosave
        :aria-busy="save.pending.value || undefined"
        @submit.prevent="save.save"
      >
        <CAutosave
          class="contents"
          :state="save.snapshot.value.state"
          :message="save.snapshot.value.message"
          :dirty="save.dirty.value"
          :pending="save.pending.value"
          :login-required="save.snapshot.value.loginRequired"
          :login-href="loginHref"
          @retry="save.save"
        />
        <ProfileFields
          :values="save.values.value"
          :fields="save.fields.value"
          :disabled="!validVersion(profile.version)"
          @text="(name, value) => save.set(name, value, 'text')"
          @choice="choose"
          @blur="save.flush"
        />

        <p v-if="!validVersion(profile.version)" class="text-sm text-fg-2" role="status">暂时无法保存，请稍后再试。</p>
        <div class="c-formbar" :hidden="enhanced">
          <button type="submit" class="c-btn c-btn--primary" data-autosave-button :hidden="enhanced" :disabled="save.pending.value">保存</button>
        </div>
      </form>
    </section>

    <section id="namecard" class="scroll-mt-24" aria-labelledby="me-namecard" data-namecard>
      <SectionHead title="名片背景" heading-id="me-namecard" />
      <CAutosave
        class="contents"
        :state="save.snapshot.value.state"
        :message="save.snapshot.value.message"
        :dirty="save.dirty.value"
        :pending="save.pending.value"
        :login-required="save.snapshot.value.loginRequired"
        :login-href="loginHref"
        @retry="save.save"
      />
      <NamecardPicker
        :value="save.values.value.namecard"
        :user-id="profile.id"
        :nickname="save.values.value.nickname"
        :avatar-src="cardFace"
        :disabled="!validVersion(profile.version)"
        @choose="(slug) => choose({ namecard: slug })"
      />
      <p v-for="(error, index) in save.fields.value.namecard ?? []" :key="index" class="c-field__error" role="alert">{{ error }}</p>
    </section>

    <section id="game-accounts" class="scroll-mt-24" aria-labelledby="me-games">
      <div class="c-sectionhead">
        <h2 id="me-games">游戏 ID 与段位</h2>
        <button
          v-if="!addingGame && profile.game_accounts.length < 5"
          type="button"
          class="c-btn c-btn--secondary c-btn--sm"
          @click="addingGame = true"
        >
          <CIcon name="plus" />添加游戏 ID
        </button>
      </div>
      <div v-if="addingGame" class="c-panel mb-4 max-w-xl">
        <div class="c-panel__head">
          <h3 class="text-base font-semibold">绑定游戏 ID</h3>
          <button type="button" class="c-btn c-btn--quiet c-btn--sm" @click="addingGame = false">取消</button>
        </div>
        <GameAccountCreate class="mt-4" @created="onGameCreated" />
      </div>
      <div v-if="profile.game_accounts.length" class="flex flex-col gap-4 max-w-2xl">
        <template v-for="account in profile.game_accounts" :key="account.id">
          <div v-if="editingGameId === account.id" class="c-panel">
            <div class="c-panel__head">
              <h3 class="font-code text-lg">{{ account.battletag }}</h3>
              <button type="button" class="c-btn c-btn--quiet c-btn--sm" @click="onGameDone">完成</button>
            </div>
            <GameAccountEditor class="mt-4" :account="account" @done="onGameDone" />
          </div>
          <GameAccountCard
            v-else
            :account="account"
            :pending="removeGame.pending.value && deletingGameId === account.id"
            @edit="editingGameId = $event"
            @remove="deleteGame"
          />
        </template>
      </div>
      <CEmpty v-else-if="!addingGame" title="还没有绑定游戏 ID">
        <button type="button" class="c-btn c-btn--primary" @click="addingGame = true">绑定游戏 ID</button>
      </CEmpty>
      <CMutationError :message="removeGame.message.value" :uncertain="removeGame.uncertain.value" :pending="removeGame.pending.value" @retry="removeGame.retry" />
    </section>

    <section id="contacts" class="scroll-mt-24" aria-labelledby="me-contacts">
      <div class="c-sectionhead">
        <h2 id="me-contacts">联系方式</h2>
        <button
          v-if="!addingContact"
          type="button"
          class="c-btn c-btn--secondary c-btn--sm"
          @click="addingContact = true"
        >
          <CIcon name="plus" />添加联系方式
        </button>
      </div>
      <div v-if="addingContact" class="c-panel mb-4 max-w-xl">
        <div class="c-panel__head">
          <h3 class="text-base font-semibold">添加联系方式</h3>
          <button type="button" class="c-btn c-btn--quiet c-btn--sm" @click="addingContact = false">取消</button>
        </div>
        <ContactCreate class="mt-4" @created="onContactCreated" />
      </div>
      <ul v-if="profile.contacts.length" class="c-rows max-w-2xl">
        <li v-for="contact in profile.contacts" :key="contact.id" class="c-row c-row--plain">
          <template v-if="editingContactId === contact.id">
            <div class="w-full">
              <div class="mb-3 flex items-center justify-between gap-2">
                <span class="font-semibold">{{ contactLabels[contact.type] ?? contact.type }}</span>
                <button type="button" class="c-btn c-btn--quiet c-btn--sm" @click="onContactDone">完成</button>
              </div>
              <ContactEditor :contact="contact" @done="onContactDone" />
            </div>
          </template>
          <template v-else>
            <div class="c-row__main flex flex-wrap items-center gap-3">
              <span class="c-tag">{{ contactLabels[contact.type] ?? contact.type }}</span>
              <span class="font-code text-base text-fg">{{ contact.value }}</span>
            </div>
            <div class="flex shrink-0 items-center gap-2">
              <button type="button" class="c-btn c-btn--secondary c-btn--sm" @click="editingContactId = contact.id">
                <CIcon name="edit" />编辑
              </button>
              <button
                type="button"
                class="c-btn c-btn--danger c-btn--sm"
                :disabled="removeContact.pending.value && deletingContactId === contact.id"
                @click="deleteContact(contact.id)"
              >
                <CIcon name="trash" />删除
              </button>
            </div>
          </template>
        </li>
      </ul>
      <CEmpty v-else-if="!addingContact" title="还没有填写联系方式">
        <button type="button" class="c-btn c-btn--primary" @click="addingContact = true">添加联系方式</button>
      </CEmpty>
      <CMutationError :message="removeContact.message.value" :uncertain="removeContact.uncertain.value" :pending="removeContact.pending.value" @retry="removeContact.retry" />
    </section>
  </PersonalLayout>
</template>
