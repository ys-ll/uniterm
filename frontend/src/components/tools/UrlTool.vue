<template>
  <div class="pane url-root">
    <div class="pane-toolbar url-toolbar">
      <el-radio-group v-model="mode" size="small">
        <el-radio-button value="convert">{{ t('tools.urlModeConvert') }}</el-radio-button>
        <el-radio-button value="inspect">{{ t('tools.urlModeInspect') }}</el-radio-button>
        <el-radio-button value="params">{{ t('tools.urlModeParams') }}</el-radio-button>
        <el-radio-button value="build">{{ t('tools.urlModeBuild') }}</el-radio-button>
      </el-radio-group>
      <span class="url-spacer"></span>
      <el-button size="small" :disabled="!copyText" @click="copy(copyText)">{{ t('tools.copyAll') }}</el-button>
    </div>

    <template v-if="mode === 'convert'">
      <div class="pane-subtoolbar url-input-bar">
        <span class="url-inline-label">{{ t('tools.urlOp') }}</span>
        <el-radio-group v-model="op" size="small">
          <el-radio-button value="encode">{{ t('tools.urlEncode') }}</el-radio-button>
          <el-radio-button value="decode">{{ t('tools.urlDecode') }}</el-radio-button>
        </el-radio-group>
        <span class="url-inline-label">{{ t('tools.urlScope') }}</span>
        <el-radio-group v-model="scope" size="small">
          <el-radio-button value="uri">{{ t('tools.urlFull') }}</el-radio-button>
          <el-radio-button value="component">{{ t('tools.urlComponent') }}</el-radio-button>
        </el-radio-group>
      </div>
      <el-input
        v-model="convertInput"
        type="textarea"
        class="mono-input"
        :rows="4"
        resize="vertical"
        :placeholder="t('tools.urlInputPlaceholder')"
      />
      <div class="url-result-head">
        <span class="pane-label">{{ t('tools.urlResult') }}</span>
        <el-button size="small" :disabled="!conversion.value" @click="copy(conversion.value)">{{ t('common.copy') }}</el-button>
      </div>
      <div v-if="conversion.error" class="error-line">{{ t('tools.urlDecodeFailed') }}</div>
      <div v-else class="hash-row single">
        <span class="hash-value">{{ conversion.value || '—' }}</span>
        <el-button size="small" :disabled="!conversion.value" @click="copy(conversion.value)">{{ t('common.copy') }}</el-button>
      </div>
    </template>

    <template v-else-if="mode === 'inspect'">
      <el-input
        v-model="inspectInput"
        type="textarea"
        class="mono-input"
        :rows="2"
        resize="vertical"
        :placeholder="t('tools.urlInputPlaceholder')"
      />
      <div v-if="!inspection.ok" class="error-line">{{ t('tools.urlInvalid') }}</div>
      <div v-else class="hash-list url-rows">
        <div v-for="row in inspectRows" :key="row.label" class="hash-row">
          <span class="hash-name">{{ row.label }}</span>
          <span class="hash-value">{{ row.value || '—' }}</span>
          <el-button size="small" :disabled="!row.value" @click="copy(row.value)">{{ t('common.copy') }}</el-button>
        </div>
      </div>
    </template>

    <template v-else-if="mode === 'params'">
      <el-input
        v-model="paramsInput"
        type="textarea"
        class="mono-input"
        :rows="2"
        resize="vertical"
        :placeholder="t('tools.urlInputPlaceholder')"
      />
      <div v-if="!paramsOk" class="error-line">{{ t('tools.urlInvalid') }}</div>
      <template v-else>
        <div class="pane-subtoolbar url-actions">
          <span class="pane-label">{{ t('tools.urlParse') }}</span>
          <el-button size="small" @click="addParam">{{ t('tools.urlAddParam') }}</el-button>
          <el-button size="small" :disabled="!copyText" @click="applyParams">{{ t('tools.urlApply') }}</el-button>
        </div>
        <div v-if="!paramsList.length" class="url-empty">{{ t('tools.urlEmpty') }}</div>
        <div v-for="(param, index) in paramsList" :key="index" class="hash-row url-param-row">
          <el-input v-model="param.key" size="small" class="mono-input" :placeholder="t('tools.urlParamName')" />
          <el-input v-model="param.value" size="small" class="mono-input" :placeholder="t('tools.urlParamValue')" />
          <el-button size="small" @click="removeParam(index)">{{ t('tools.urlRemove') }}</el-button>
        </div>
        <div class="url-result-head">
          <span class="pane-label">{{ t('tools.urlQueryString') }}</span>
          <el-button size="small" :disabled="!queryString" @click="copy(queryString)">{{ t('common.copy') }}</el-button>
        </div>
        <div class="hash-row single">
          <span class="hash-value">{{ queryString || '—' }}</span>
          <el-button size="small" :disabled="!queryString" @click="copy(queryString)">{{ t('common.copy') }}</el-button>
        </div>
      </template>
    </template>

    <template v-else>
      <div class="url-build-grid">
        <label>
          <span class="pane-label">{{ t('tools.urlProtocol') }}</span>
          <el-input v-model="buildFields.protocol" size="small" class="mono-input" placeholder="https" />
        </label>
        <label>
          <span class="pane-label">{{ t('tools.urlHost') }}</span>
          <el-input v-model="buildFields.host" size="small" class="mono-input" placeholder="example.com" />
        </label>
        <label>
          <span class="pane-label">{{ t('tools.urlPort') }}</span>
          <el-input v-model="buildFields.port" size="small" class="mono-input" placeholder="8443" />
        </label>
        <label>
          <span class="pane-label">{{ t('tools.urlPath') }}</span>
          <el-input v-model="buildFields.path" size="small" class="mono-input" placeholder="/path" />
        </label>
        <label>
          <span class="pane-label">{{ t('tools.urlQuery') }}</span>
          <el-input v-model="buildFields.query" size="small" class="mono-input" placeholder="q=uniterm" />
        </label>
        <label>
          <span class="pane-label">{{ t('tools.urlHash') }}</span>
          <el-input v-model="buildFields.hash" size="small" class="mono-input" placeholder="section" />
        </label>
      </div>
      <div class="url-hint">{{ t('tools.urlBuildHint') }}</div>
      <div class="url-result-head">
        <span class="pane-label">{{ t('tools.urlResult') }}</span>
        <el-button size="small" :disabled="!builtUrl" @click="copy(builtUrl)">{{ t('common.copy') }}</el-button>
      </div>
      <div class="hash-row single">
        <span class="hash-value">{{ builtUrl || '—' }}</span>
        <el-button size="small" :disabled="!builtUrl" @click="copy(builtUrl)">{{ t('common.copy') }}</el-button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from '../../i18n'
import { useCopyText } from '../../composables/useCopyText'
import {
  applyParamsToUrl,
  buildQueryString,
  buildUrl,
  convertUrl,
  inspectUrl,
  parseQueryParams,
  type QueryParam,
  type UrlMode,
  type UrlScope,
} from '../../utils/urlTool'

const { t } = useI18n()
const copy = useCopyText()

const mode = ref<'convert' | 'inspect' | 'params' | 'build'>('convert')
const op = ref<UrlMode>('encode')
const scope = ref<UrlScope>('uri')
const convertInput = ref('')
const inspectInput = ref('https://example.com:8443/a%20b?q=hello%20world&page=2#top')
const paramsInput = ref('https://example.com/search?q=uniterm&tag=vue#top')
const paramsList = ref<QueryParam[]>([])
const buildFields = reactive({ protocol: 'https', host: 'example.com', port: '', path: '/path', query: 'q=uniterm', hash: '' })

const conversion = computed(() => convertUrl(convertInput.value, op.value, scope.value))
const inspection = computed(() => inspectUrl(inspectInput.value))
const paramsOk = computed(() => parseQueryParams(paramsInput.value).ok)
const queryString = computed(() => buildQueryString(paramsList.value))
const builtUrl = computed(() => buildUrl(buildFields))

const inspectRows = computed(() => {
  const view = inspection.value.view
  if (!view) return []
  return [
    { label: t('tools.urlProtocol'), value: view.protocol },
    { label: t('tools.urlHost'), value: view.host },
    { label: t('tools.urlHostname'), value: view.hostname },
    { label: t('tools.urlPort'), value: view.port },
    { label: t('tools.urlOrigin'), value: view.origin },
    { label: t('tools.urlPath'), value: view.pathname },
    { label: t('tools.urlQuery'), value: view.search },
    { label: t('tools.urlHash'), value: view.hash },
    { label: t('tools.urlUser'), value: view.username },
    { label: t('tools.urlDecodedPath'), value: view.decodedPath },
    { label: t('tools.urlDecodedQuery'), value: view.decodedQuery },
  ]
})

watch(paramsInput, (raw) => {
  paramsList.value = parseQueryParams(raw).params.map(p => ({ ...p }))
}, { immediate: true })

function addParam() {
  paramsList.value.push({ key: '', value: '' })
}
function removeParam(index: number) {
  paramsList.value.splice(index, 1)
}
function applyParams() {
  const next = applyParamsToUrl(paramsInput.value, paramsList.value)
  if (next) paramsInput.value = next
}

const copyText = computed(() => {
  switch (mode.value) {
    case 'convert': return conversion.value.value
    case 'inspect': return inspectRows.value.map(r => `${r.label}: ${r.value || '—'}`).join('\n')
    case 'params': return queryString.value
    case 'build': return builtUrl.value
  }
})
</script>

<style scoped>
.url-root {
  display: flex;
  flex-direction: column;
  gap: 0.5rem;
  min-height: 0;
  overflow: auto;
}
.url-toolbar {
  flex-wrap: wrap;
  row-gap: 0.375rem;
}
.url-spacer {
  flex: 1;
}
.url-inline-label {
  color: var(--text-muted, #888);
  font-size: 0.75rem;
  white-space: nowrap;
}
.url-input-bar,
.url-actions {
  flex-wrap: wrap;
  row-gap: 0.375rem;
}
.url-rows {
  overflow: auto;
}
.url-result-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-top: 0.25rem;
}
.url-param-row {
  gap: 0.5rem;
}
.url-build-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.5rem;
}
.url-build-grid label {
  display: flex;
  flex-direction: column;
  gap: 0.25rem;
  min-width: 0;
}
.url-hint,
.url-empty {
  color: var(--text-muted, #888);
  font-size: 0.75rem;
}
</style>
