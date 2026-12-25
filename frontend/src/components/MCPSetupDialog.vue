<template>
  <el-dialog append-to-body
    :model-value="visible"
    @update:model-value="() => emit('close')"
    :title="t('mcp.setupTitle')"
    width="46rem"
    top="6vh"
    :close-on-click-modal="false"
  >
    <div class="mcp-setup">
      <SimpleAlert type="warning" show-icon class="mcp-setup-once">
        {{ t('mcp.tokenOnceWarning') }}
      </SimpleAlert>

      <div class="mcp-setup-token">
        <span class="mcp-setup-label">{{ t('mcp.bearerToken') }}</span>
        <div class="mcp-setup-token-row">
          <code>{{ token }}</code>
          <el-tooltip :content="copied === 'token' ? t('common.copied') : t('common.copy')" placement="top">
            <el-button link :type="copied === 'token' ? ('success' as const) : ('default' as const)" @click="copy('token', token)">
              <el-icon size="0.875rem"><Check v-if="copied === 'token'" /><Copy v-else /></el-icon>
            </el-button>
          </el-tooltip>
        </div>
      </div>

      <div v-if="allowRemote">
        <label class="mcp-setup-label" for="mcp-remote-host">{{ t('mcp.remoteHost') }}</label>
        <el-input id="mcp-remote-host" v-model="remoteHost" placeholder="192.168.1.100" />
        <p class="mcp-setup-hint">{{ t('mcp.remoteHostHint') }}</p>
      </div>

      <div class="mcp-setup-tabs">
        <div class="mcp-tab-list" role="tablist">
          <button
            v-for="c in clients"
            :key="c.id"
            type="button"
            role="tab"
            class="mcp-tab"
            :class="{ active: activeClient === c.id }"
            :aria-selected="activeClient === c.id"
            @click="activeClient = c.id"
          >{{ c.label }}</button>
        </div>
        <div v-if="activeClientConfig" class="mcp-tab-panel" role="tabpanel">
          <p v-if="activeClientConfig.hint" class="mcp-setup-hint">{{ activeClientConfig.hint }}</p>
          <div class="mcp-setup-cmd">
            <pre>{{ activeClientConfig.config }}</pre>
            <el-tooltip :content="copied === activeClientConfig.id ? t('common.copied') : t('common.copy')" placement="top">
              <el-button link class="mcp-setup-copy" :type="copied === activeClientConfig.id ? ('success' as const) : ('default' as const)" @click="copy(activeClientConfig.id, activeClientConfig.config)">
                <el-icon size="0.875rem"><Check v-if="copied === activeClientConfig.id" /><Copy v-else /></el-icon>
              </el-button>
            </el-tooltip>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <el-button type="primary" @click="emit('close')">{{ t('common.done') }}</el-button>
    </template>
  </el-dialog>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { writeClipboard } from '../composables/useClipboardWrite'
import { Check, Copy } from '@lucide/vue'
import SimpleAlert from './SimpleAlert.vue'

const { t } = useI18n()

const props = defineProps<{
  visible: boolean
  token: string
  port: number
  allowRemote?: boolean
}>()

const emit = defineEmits<{
  (e: 'close'): void
}>()

const activeClient = ref('claude')
const copied = ref('')
const remoteHost = ref('')

watch(() => props.visible, v => {
  if (v) {
    activeClient.value = 'claude'
    copied.value = ''
  }
})

const url = computed(() => {
  const host = props.allowRemote ? remoteHost.value.trim() || 'YOUR_HOST_IP' : '127.0.0.1'
  const authority = host.includes(':') && !host.startsWith('[') ? `[${host}]` : host
  return `http://${authority}:${props.port}/mcp`
})

const clients = computed(() => [
  {
    id: 'claude',
    label: 'Claude Code',
    hint: t('mcp.claudeHint'),
    config: `claude mcp add --transport http uniterm ${url.value} \\\n  --header "Authorization: Bearer ${props.token}"`,
  },
  {
    id: 'codex',
    label: 'Codex',
    hint: t('mcp.codexHint'),
    config: `[mcp_servers.uniterm]\nurl = "${url.value}"\nhttp_headers = { "Authorization" = "Bearer ${props.token}" }`,
  },
  {
    id: 'zcode',
    label: 'ZCode',
    hint: t('mcp.zcodeHint'),
    config: JSON.stringify({
      mcp: {
        servers: {
          uniterm: {
            type: 'http',
            url: url.value,
            headers: { Authorization: `Bearer ${props.token}` },
          },
        },
      },
    }, null, 2),
  },
  {
    id: 'trae',
    label: 'Trae',
    hint: t('mcp.traeHint'),
    config: JSON.stringify({
      mcpServers: {
        uniterm: {
          url: url.value,
          headers: { Authorization: `Bearer ${props.token}` },
        },
      },
    }, null, 2),
  },
  {
    id: 'workbuddy',
    label: 'WorkBuddy',
    hint: t('mcp.workbuddyHint'),
    config: JSON.stringify({
      mcpServers: {
        uniterm: {
          type: 'streamableHttp',
          url: url.value,
          headers: { Authorization: `Bearer ${props.token}` },
        },
      },
    }, null, 2),
  },
  {
    id: 'dsh',
    label: 'DeepSeek',
    hint: t('mcp.dshHint'),
    // Cordis overlay YAML snippet; token kept via env indirection (DSH's own
    // doc pattern) so the secret isn't inline in the config file.
    config: [
      '- id: mcp-uniterm',
      "  name: '@deepseek-ai/dsh-mcp-client'",
      '  config:',
      '    serverName: uniterm',
      '    transport: streamable-http',
      `    url: ${url.value}`,
      '    headers:',
      '      Authorization: !!js `Bearer ${process.env.UNITERM_MCP_TOKEN}`',
      '    toolCallTimeoutMs: 130000',
    ].join('\n'),
  },
  {
    id: 'kimi',
    label: 'Kimi',
    hint: t('mcp.kimiHint'),
    config: `kimi mcp add --transport http uniterm ${url.value} \\\n  --header "Authorization: Bearer ${props.token}"`,
  },
  {
    id: 'gemini',
    label: 'Gemini',
    hint: t('mcp.geminiHint'),
    config: JSON.stringify({
      mcpServers: {
        uniterm: {
          type: 'http',
          url: url.value,
          headers: { Authorization: `Bearer ${props.token}` },
        },
      },
    }, null, 2),
  },
])

const activeClientConfig = computed(() => clients.value.find(c => c.id === activeClient.value) ?? clients.value[0])

async function copy(key: string, text: string) {
  await writeClipboard(text)
  copied.value = key
  setTimeout(() => { if (copied.value === key) copied.value = '' }, 2000)
}
</script>

<style scoped>
.mcp-setup {
  display: flex;
  flex-direction: column;
  gap: 0.875rem;
}
/* Seven client tabs: let the strip wrap to two rows instead of scrolling. */
.mcp-tab-list {
  display: flex;
  flex-wrap: wrap;
  gap: 0 0.75rem;
  border-bottom: 1px solid var(--el-border-color-lighter);
}
.mcp-tab {
  padding: 0.5rem 0.5rem;
  margin-bottom: -1px;
  border: none;
  border-bottom: 2px solid transparent;
  background: transparent;
  color: var(--text-secondary);
  font-size: 0.8125rem;
  cursor: pointer;
}
.mcp-tab:hover {
  color: var(--accent);
}
.mcp-tab.active {
  color: var(--accent);
  border-bottom-color: var(--accent);
}
.mcp-tab-panel {
  padding-top: 0.75rem;
}
.mcp-setup-once {
  border-radius: var(--radius-sm);
}
.mcp-setup-token {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
}
.mcp-setup-label {
  font-size: 0.75rem;
  color: var(--text-muted);
}
.mcp-setup-token-row {
  display: flex;
  align-items: center;
  gap: 0.5rem;
}
.mcp-setup-token-row code {
  flex: 1;
  font-family: var(--font-mono);
  font-size: 0.75rem;
  padding: 0.4rem 0.6rem;
  background: var(--bg-surface);
  color: var(--text-primary);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  white-space: nowrap;
  overflow-x: auto;
  user-select: all;
}
.mcp-setup-hint {
  font-size: 0.75rem;
  color: var(--text-muted);
  margin: 0 0 0.5rem;
}
.mcp-setup-cmd {
  position: relative;
  display: flex;
  align-items: flex-start;
  gap: 0.375rem;
}
.mcp-setup-cmd pre {
  flex: 1;
  margin: 0;
  padding: 0.625rem 0.75rem;
  font-family: var(--font-mono);
  font-size: 0.72rem;
  line-height: 1.5;
  background: var(--bg-surface);
  color: var(--text-primary);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-sm);
  white-space: pre-wrap;
  word-break: break-all;
  user-select: all;
}
.mcp-setup-copy {
  flex-shrink: 0;
}
</style>
