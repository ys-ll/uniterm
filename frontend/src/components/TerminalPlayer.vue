<template>
  <el-dialog
    v-model="visible"
    :title="t('record.player')"
    width="820px"
    append-to-body
    :close-on-click-modal="false"
    @open="onOpen"
    @closed="onClosed"
  >
    <div class="player-body">
      <div ref="xtermHostRef" class="player-xterm-host"></div>

      <div class="player-controls">
        <el-button
          size="small"
          type="primary"
          :disabled="!ready || events.length === 0"
          @click="togglePlay"
        >
          {{ playing ? t('record.pauseBtn') : t('record.playBtn') }}
        </el-button>

        <span class="player-time">{{ formatTime(currentTime) }} / {{ formatTime(duration) }}</span>

        <el-slider
          :model-value="progressPercent"
          :min="0"
          :max="100"
          :step="0.1"
          :disabled="!ready || events.length === 0"
          class="player-slider"
          @input="onSeekInput"
        />

        <span class="player-speed-label">{{ t('record.speed') }}</span>
        <el-select
          v-model="speed"
          size="small"
          class="player-speed"
        >
          <el-option :value="0.5" label="0.5x" />
          <el-option :value="1" label="1x" />
          <el-option :value="2" label="2x" />
          <el-option :value="4" label="4x" />
        </el-select>
      </div>

      <div class="player-controls">
        <el-button size="small" :disabled="!ready || !hasNext" @click="jumpToNext">
          {{ t('record.nextOutput') }}
        </el-button>
        <el-checkbox v-model="skipIdle" size="small">{{ t('record.skipIdle') }}</el-checkbox>
      </div>
      <div v-if="warning" class="player-warning">{{ warning }}</div>
    </div>
  </el-dialog>
</template>

<script setup lang="ts">
import { ref, computed, watch, nextTick, onBeforeUnmount } from 'vue'
import { Terminal } from '@xterm/xterm'
import { FitAddon } from '@xterm/addon-fit'
import '@xterm/xterm/css/xterm.css'
import { useI18n } from '../i18n'

import { RecorderGetContent } from '../../bindings/github.com/ys-ll/uniterm/app'
import { parseCastContent, type ParsedCastHeader } from '../services/terminalRecorder'
import { useTerminalPlayback } from '../composables/useTerminalPlayback'
import { getXtermTheme } from '../composables/useTerminal'
import { useSettingsStore } from '../stores/settingsStore'

const { t } = useI18n()
const settingsStore = useSettingsStore()

const props = defineProps<{ visible: boolean; filePath: string }>()
const emit = defineEmits<{ 'update:visible': [boolean] }>()

const visible = computed({
  get: () => props.visible,
  set: (v) => emit('update:visible', v),
})

const xtermHostRef = ref<HTMLDivElement>()
let terminal: Terminal | null = null
let fitAddon: FitAddon | null = null

const ready = ref(false)
const warning = ref('')
const header = ref<ParsedCastHeader | null>(null)
const {
  events, playing, currentTime, duration, speed, skipIdle, progressPercent, hasNext,
  load, togglePlay, seek, jumpToNext,
} = useTerminalPlayback(data => terminal?.write(data), () => terminal?.reset())


async function onOpen() {
  warning.value = ''
  ready.value = false
  load([], 0)
  header.value = null

  // 加载 cast 文件
  let content: string
  try {
    content = await RecorderGetContent(props.filePath)
  } catch (e: any) {
    warning.value = t('record.loadFailed', { error: String(e?.message ?? e) })
    return
  }
  const parsed = parseCastContent(content)
  load(parsed.events, parsed.duration)
  header.value = parsed.header
  if (events.value.length === 0) {
    warning.value = t('record.emptyList')
    return
  }

  // 初始化 xterm
  await nextTick()
  if (!xtermHostRef.value) return
  if (terminal) {
    terminal.dispose()
    terminal = null
  }
  const themeName = settingsStore.settings.terminal.theme || 'aiops-dark'
  const theme = getXtermTheme(themeName, settingsStore.settings.customTerminalThemes)
  const cols = header.value?.width || 80
  const rows = header.value?.height || 24
  terminal = new Terminal({
    fontSize: 13,
    fontFamily: 'JetBrains Mono Variable, monospace',
    theme,
    cursorBlink: false,
    cursorStyle: 'block',
    cols,
    rows,
    scrollback: 5000,
    allowProposedApi: true,
    disableStdin: true,
  })
  fitAddon = new FitAddon()
  terminal.loadAddon(fitAddon)
  terminal.open(xtermHostRef.value)
  try {
    fitAddon.fit()
  } catch {
    // ignore fit error
  }
  ready.value = true
  // 提示敏感数据
  warning.value = t('record.sensitiveWarning')
}

function onClosed() {
  load([], 0)
  if (terminal) {
    terminal.dispose()
    terminal = null
  }
  fitAddon = null
  ready.value = false
}

function onSeekInput(val: number | number[]) {
  if (!terminal || !events.value.length) return
  const percent = Array.isArray(val) ? val[0] : val
  seek((percent / 100) * duration.value)
}

function formatTime(sec: number): string {
  if (!sec || sec <= 0) return '00:00'
  const total = Math.floor(sec)
  const mm = Math.floor(total / 60).toString().padStart(2, '0')
  const ss = (total % 60).toString().padStart(2, '0')
  return `${mm}:${ss}`
}

// visible 关闭时清理
watch(() => props.visible, (v) => {
  if (!v) {
    onClosed()
  }
})

onBeforeUnmount(() => {
  onClosed()
})

</script>

<style scoped>
.player-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
}
.player-xterm-host {
  width: 100%;
  height: 420px;
  background: #000;
  border-radius: 6px;
  overflow: hidden;
}
.player-controls {
  display: flex;
  align-items: center;
  gap: 10px;
  flex-wrap: wrap;
}
.player-time {
  font-family: var(--font-mono);
  font-size: 12px;
  color: var(--text-secondary);
  min-width: 100px;
}
.player-slider {
  flex: 1;
  min-width: 200px;
}
.player-speed-label {
  font-size: 12px;
  color: var(--text-secondary);
}
.player-speed {
  width: 90px;
}
.player-warning {
  font-size: 12px;
  color: var(--el-color-warning);
  padding: 8px 12px;
  background: var(--el-fill-color-light);
  border-radius: 4px;
}
</style>
