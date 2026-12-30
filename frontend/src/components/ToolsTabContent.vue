<template>
  <div ref="toolsTabRef" class="tools-tab-content">
    <div class="tools-sidebar" :class="{ collapsed: sidebarCollapsed, 'no-anim': !sidebarAnimReady }">
      <button
        class="sidebar-collapse-btn"
        :title="t('settings.toggleSidebar')"
        @click="sidebarCollapsed = !sidebarCollapsed"
      >
        <el-icon><component :is="sidebarCollapsed ? ChevronRight : ChevronLeft" /></el-icon>
      </button>
      <div
        v-for="tool in TOOLS"
        :key="tool.key"
        class="tools-category"
        :class="{ active: activeSubTab === tool.key }"
        @click="activeSubTab = tool.key"
      >
        <el-icon class="category-icon"><component :is="tool.icon" /></el-icon>
        <span v-if="!sidebarCollapsed" class="category-label">{{ t(tool.labelKey) }}</span>
      </div>
    </div>

    <div class="tools-panel">
      <div class="tools-inner" :class="{ 'is-json-tool': activeSubTab === 'json' }">
        <KeepAlive>
          <component :is="activeTool.component" />
        </KeepAlive>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, onActivated, onMounted, onUnmounted, ref, type Component } from 'vue'
import { useI18n } from '../i18n'
import {
  Binary, CalendarClock, ChevronLeft, ChevronRight, Clock, Dices, FileBraces,
  Hash, KeySquare, Link, Network, Regex,
} from '@lucide/vue'
import JsonTool from './tools/JsonTool.vue'
import HashTool from './tools/HashTool.vue'
import EncodeTool from './tools/EncodeTool.vue'
import UrlTool from './tools/UrlTool.vue'
import JwtTool from './tools/JwtTool.vue'
import TimestampTool from './tools/TimestampTool.vue'
import CronTool from './tools/CronTool.vue'
import UuidTool from './tools/UuidTool.vue'
import RegexTool from './tools/RegexTool.vue'
import IPCalcTool from './tools/IPCalcTool.vue'

const { t } = useI18n()

interface ToolEntry {
  key: string
  labelKey: string
  icon: Component
  component: Component
}

const TOOLS: ToolEntry[] = [
  { key: 'json', labelKey: 'tools.jsonFormat', icon: FileBraces, component: JsonTool },
  { key: 'hash', labelKey: 'tools.hash', icon: Hash, component: HashTool },
  { key: 'encode', labelKey: 'tools.base64Hex', icon: Binary, component: EncodeTool },
  { key: 'url', labelKey: 'tools.url', icon: Link, component: UrlTool },
  { key: 'jwt', labelKey: 'tools.jwt', icon: KeySquare, component: JwtTool },
  { key: 'timestamp', labelKey: 'tools.timestamp', icon: Clock, component: TimestampTool },
  { key: 'cron', labelKey: 'tools.cron', icon: CalendarClock, component: CronTool },
  { key: 'uuid', labelKey: 'tools.uuid', icon: Dices, component: UuidTool },
  { key: 'regex', labelKey: 'tools.regex', icon: Regex, component: RegexTool },
  { key: 'ipcalc', labelKey: 'tools.ipcalc', icon: Network, component: IPCalcTool },
]

const activeSubTab = ref('json')
const activeTool = computed(() => TOOLS.find(tl => tl.key === activeSubTab.value) ?? TOOLS[0])

// Auto-collapse mirrors the settings page: below the width where the expanded
// sidebar (~13rem) plus a usable tool pane (~31rem) fit, collapse to icons.
const toolsTabRef = ref<HTMLElement>()
const sidebarCollapsed = ref(false)
const sidebarAnimReady = ref(false)

function updateSidebarCollapse() {
  const el = toolsTabRef.value
  if (!el) return
  const rem = parseFloat(getComputedStyle(document.documentElement).fontSize)
  sidebarCollapsed.value = el.clientWidth < 44 * rem
}

let sidebarResizeObserver: ResizeObserver | null = null

onMounted(() => {
  updateSidebarCollapse()
  requestAnimationFrame(() => {
    requestAnimationFrame(() => sidebarAnimReady.value = true)
  })
  if (toolsTabRef.value) {
    sidebarResizeObserver = new ResizeObserver(updateSidebarCollapse)
    sidebarResizeObserver.observe(toolsTabRef.value)
  }
})

onUnmounted(() => {
  sidebarResizeObserver?.disconnect()
  sidebarResizeObserver = null
})

// Re-activation re-attaches the DOM and can flip the collapsed decision while
// the width transition is enabled; suppress the transition for one frame so
// the correction lands instantly.
onActivated(() => {
  sidebarAnimReady.value = false
  updateSidebarCollapse()
  requestAnimationFrame(() => {
    requestAnimationFrame(() => sidebarAnimReady.value = true)
  })
})
</script>
