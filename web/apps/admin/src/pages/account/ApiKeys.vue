<script setup lang="ts">
import { computed, shallowRef } from "vue"
import { deleteApiAdminApiKeysId, getApiAdminApiKeys, postApiAdminApiKeys, type GetApiAdminApiKeysOut, type PostApiAdminApiKeysOut } from "@sjtu-ow/api"
import { useAdminApi } from "../../core/api"
import { useAdminAction } from "../../core/use-action"
import AdminPage from "../../components/AdminPage.vue"
import ResourceState from "../../components/management/ResourceState.vue"
import ActionState from "../../components/management/ActionState.vue"
import ConfirmAction from "../../components/management/ConfirmAction.vue"
import { useResource } from "../management/use-resource"
import { timestamp } from "../activities/domain"

// 335: make, see and end your own API keys. A key acts as you (the same
// rights as signing in); the plain key is shown once, right after it is made.
const api = useAdminApi()
const resource = useResource(() => true, signal => getApiAdminApiKeys(api, { signal }))
const name = shallowRef("")
const fresh = shallowRef<PostApiAdminApiKeysOut | null>(null)
const copied = shallowRef(false)
const keys = computed(() => resource.data.value?.keys ?? [])
const full = computed(() => keys.value.length >= (resource.data.value?.max_active ?? 10))
const make = useAdminAction<string, PostApiAdminApiKeysOut>(
  (body, extras) => postApiAdminApiKeys(api, { name: body }, extras),
  result => { fresh.value = result; copied.value = false; name.value = ""; void resource.refresh() })
const end = useAdminAction<number, unknown>(
  (id, extras) => deleteApiAdminApiKeysId(api, id, extras),
  () => { void resource.refresh() })
async function copy(text: string) {
  try {
    await navigator.clipboard.writeText(text)
    copied.value = true
  } catch {
    copied.value = false
  }
}
// 336: how to connect an assistant (MCP, Streamable HTTP).
const endpoint = computed(() => window.location.origin + (resource.data.value?.mcp_path ?? ""))
const shownKey = computed(() => fresh.value?.plaintext ?? "<你的密钥>")
const configJSON = computed(() => JSON.stringify({ mcpServers: { "sjtu-ow": { type: "http", url: endpoint.value, headers: { Authorization: `Bearer ${shownKey.value}` } } } }, null, 2))
const claudeCode = computed(() => `claude mcp add --transport http sjtu-ow ${endpoint.value} --header "Authorization: Bearer ${shownKey.value}"`)
type Key = GetApiAdminApiKeysOut["keys"][number]
function used(key: Key) { return key.last_used_at ? timestamp(key.last_used_at) : "还没用过" }
</script>

<template>
  <AdminPage title="API 密钥" section="账号">
    <section class="b-section">
      <p class="b-section__text">API 密钥让 AI 助手或脚本以你的身份操作网站：写文章、发布、改资料、报名活动……能做的事和你登录后完全一样。每人最多 {{ resource.data.value?.max_active ?? 10 }} 把，不用了就撤销。密钥等同于你的登录，不要发给别人。</p>
      <form class="b-filters" data-api-key-new @submit.prevent="make.submit(name.trim())">
        <input v-model="name" name="name" class="c-input" maxlength="40" required aria-label="密钥名称" placeholder="起个名字，比如「我的 Claude」" :disabled="full" />
        <button class="c-btn c-btn--primary c-btn--sm" :disabled="!make.canStart.value || full || !name.trim()">生成密钥</button>
      </form>
      <p v-if="full" class="b-sub">已经有 {{ keys.length }} 把了，先撤销不用的再生成。</p>
      <ActionState :message="make.message.value" :pending="make.pending.value" :uncertain="make.uncertain.value" @retry="make.retry" />
    </section>

    <section v-if="fresh" class="b-section" data-api-key-fresh>
      <h2 class="b-section__title">「{{ fresh.key.name }}」已生成</h2>
      <p class="b-section__text">只显示这一次，关掉页面就再也看不到了。现在复制保存好。</p>
      <div class="b-filters">
        <input class="c-input b-mono" :value="fresh.plaintext" readonly aria-label="新密钥" @focus="($event.target as HTMLInputElement).select()" />
        <button type="button" class="c-btn c-btn--secondary c-btn--sm" @click="copy(fresh.plaintext)">{{ copied ? "已复制" : "复制" }}</button>
      </div>
    </section>

    <section class="b-section" data-mcp-guide>
      <h2 class="b-section__title">接入 AI 助手（MCP）</h2>
      <p class="b-section__text">地址 <span class="b-mono">{{ endpoint }}</span>，请求头 <span class="b-mono">Authorization: Bearer 密钥</span>。支持 MCP Streamable HTTP 的客户端（Claude Desktop、Claude Code、Cursor 等）都能直接连；连上后助手能看到你有权使用的全部操作。</p>
      <p class="b-sub">通用配置（JSON）：</p>
      <pre class="b-mono">{{ configJSON }}</pre>
      <p class="b-sub">Claude Code 一行命令：</p>
      <pre class="b-mono">{{ claudeCode }}</pre>
    </section>

    <section class="b-section">
      <h2 class="b-section__title">我的密钥</h2>
      <ResourceState :pending="resource.pending.value" :message="resource.message.value" :status="resource.status.value" @retry="resource.refresh" />
      <ActionState :message="end.message.value" :pending="end.pending.value" :uncertain="end.uncertain.value" @retry="end.retry" />
      <ul v-if="keys.length" class="b-list" data-api-keys>
        <li v-for="key in keys" :key="key.id">
          <span><strong>{{ key.name }}</strong> <span class="b-mono">{{ key.prefix }}…</span>
            <span class="b-sub">生成于 {{ timestamp(key.created_at) }}，最近使用：{{ used(key) }}</span>
          </span>
          <ConfirmAction title="撤销密钥" :message="`撤销「${key.name}」？用它的地方会立刻失效。`" label="撤销" :pending="!end.canStart.value" @confirm="end.submit(key.id)" />
        </li>
      </ul>
      <p v-else-if="!resource.pending.value && resource.data.value" class="b-sub">还没有密钥。</p>
    </section>
  </AdminPage>
</template>
