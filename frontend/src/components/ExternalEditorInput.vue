<template>
  <div class="editor-input">
    <el-autocomplete
      :model-value="command"
      @update:model-value="setCommand"
      @focus="initialCommand = command"
      :aria-label="t('settings.externalEditor')"
      :fetch-suggestions="suggest"
      placeholder="code -w"
      clearable
      @change="commit"
      @select="commit"
      @clear="commit"
    >
      <template #default="{ item }">{{ item.label }}</template>
    </el-autocomplete>
    <el-tooltip :content="t('settings.browse')" placement="top">
      <el-button :aria-label="t('settings.browse')" @click="browse">
        <el-icon :size="16"><FolderOpen /></el-icon>
      </el-button>
    </el-tooltip>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { FolderOpen } from '@lucide/vue'
import { GetPlatform, ListExternalEditors, OpenFileDialog } from '../../bindings/github.com/ys-ll/uniterm/app'
import { useI18n } from '../i18n'
import { msg } from '../services/message'
import { backendErrorText } from '../utils/backendError'

const props = defineProps<{ modelValue: string }>()
const emit = defineEmits<{ 'update:modelValue': [value: string]; change: [value: string] }>()
const { t } = useI18n()
const command = ref(props.modelValue)
let initialCommand = props.modelValue
watch(() => props.modelValue, value => { command.value = value })

function setCommand(value: string) {
  command.value = value
  emit('update:modelValue', value)
}

// Settings persist on commit. The dialog keeps each keystroke until Save.
function commit() {
  if (command.value !== props.modelValue) emit('change', command.value)
}

type Editor = { label: string; value: string }
const editors = ListExternalEditors().catch(() => [])
async function suggest(query: string, done: (items: Editor[]) => void) {
  const options: Editor[] = (await editors) || []
  const filter = query === initialCommand ? '' : query.toLowerCase()
  done(options.filter(item => item.label.toLowerCase().includes(filter)))
}

async function browse() {
  try {
    const path = await OpenFileDialog()
    if (!path) return
    const executable = /\s/.test(path) ? '"' + path + '"' : path
    const bundle = /\.app$/i.test(path) && await GetPlatform() === 'darwin'
    setCommand(bundle ? 'open -W -a ' + executable : executable)
    commit()
  } catch (error) {
    msg.error(backendErrorText(error))
  }
}
</script>

<style scoped>
.editor-input { display: flex; gap: 0.5rem; }
.editor-input .el-autocomplete { flex: 1; min-width: 0; }
</style>
