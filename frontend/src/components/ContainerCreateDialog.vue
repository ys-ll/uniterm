<template>
  <el-dialog
    append-to-body
    v-model="visible"
    :title="t('container.create')"
    width="35rem"
    :close-on-click-modal="false"
  >
    <el-form require-asterisk-position="right" label-position="top">
      <el-form-item :label="t('container.createDialog.image')" required :error="imageError">
        <el-input v-model="form.image" placeholder="nginx:latest" @input="imageError = ''" />
      </el-form-item>
      <el-form-item :label="t('container.createDialog.name')">
        <el-input v-model="form.name" />
      </el-form-item>
      <el-form-item :label="t('container.createDialog.ports')">
        <div class="rows">
          <div v-for="(p, i) in form.ports" :key="i" class="row">
            <el-input
              v-model="p.hostPort"
              placeholder="8080"
              class="port-input"
              :class="{ 'row-error': portErrors[i] }"
              @input="portErrors[i] = false"
            />
            <span class="row-sep">:</span>
            <el-input
              v-model="p.containerPort"
              placeholder="80"
              class="port-input"
              :class="{ 'row-error': portErrors[i] }"
              @input="portErrors[i] = false"
            />
            <el-select v-model="p.protocol" class="proto-select">
              <el-option label="tcp" value="tcp" />
              <el-option label="udp" value="udp" />
            </el-select>
            <el-button link size="small" :icon="Trash2" @click="removePort(i)" />
          </div>
          <el-button link size="small" :icon="Plus" @click="addPort">{{ t('container.createDialog.addRow') }}</el-button>
        </div>
      </el-form-item>
      <el-form-item :label="t('container.secNetwork')" :error="session?.errors.network">
        <el-select v-model="form.network" filterable clearable allow-create :loading="session?.pending.network">
          <el-option v-for="n in session?.network" :key="n.name" :value="n.name" :label="n.name" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('container.createDialog.volumes')" :error="session?.errors.volume">
        <div class="rows">
          <div v-for="(m, i) in form.mounts" :key="'m'+i" class="row">
            <el-select v-model="m.name" filterable :loading="session?.pending.volume">
              <el-option v-for="v in session?.volume" :key="v.name" :value="v.name" :label="v.name" />
            </el-select>
            <el-input v-model.trim="m.path" placeholder="/data" />
            <el-checkbox v-model="m.ro">{{ t('container.readOnly') }}</el-checkbox>
            <el-button link :icon="Trash2" @click="form.mounts.splice(i, 1)" />
          </div>
          <div v-for="(_, i) in form.volumes" :key="i" class="row">
            <el-input v-model="form.volumes[i]" placeholder="/host/path:/container/path" />
            <el-button link size="small" :icon="Trash2" @click="form.volumes.splice(i, 1)" />
          </div>
          <el-button link size="small" :icon="Plus" @click="form.volumes.push('')">{{ t('container.bindMount') }}</el-button>
          <el-button link size="small" :icon="Plus" @click="form.mounts.push({ name: '', path: '', ro: false })">{{ t('container.volumes') }}</el-button>
        </div>
      </el-form-item>
      <el-form-item :label="t('container.createDialog.env')">
        <div class="rows">
          <div v-for="(_, i) in form.env" :key="i" class="row">
            <el-input v-model="form.env[i]" placeholder="KEY=VALUE" />
            <el-button link size="small" :icon="Trash2" @click="form.env.splice(i, 1)" />
          </div>
          <el-button link size="small" :icon="Plus" @click="form.env.push('')">{{ t('container.createDialog.addRow') }}</el-button>
        </div>
      </el-form-item>
      <el-form-item v-if="session?.caps?.restart" :label="t('container.createDialog.restart')">
        <el-select v-model="form.restart" class="restart-select">
          <el-option v-for="r in restartOptions" :key="r" :label="r" :value="r" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('container.createDialog.command')">
        <el-input v-model="form.command" placeholder="sleep 3600" />
      </el-form-item>
      <el-form-item v-if="supportsTerminalOptions" :label="t('container.createDialog.terminal')">
        <div>
          <el-checkbox v-model="form.interactive">{{ t('container.createDialog.interactive') }}</el-checkbox>
          <el-checkbox v-model="form.tty">{{ t('container.createDialog.tty') }}</el-checkbox>
          <div class="field-hint">{{ t('container.createDialog.terminalHint') }}</div>
        </div>
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="visible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="creating" @click="onSubmit">{{ t('container.createDialog.create') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { Plus, Trash2 } from '@lucide/vue'
import { useI18n } from '../i18n'
import { useContainerStore } from '../stores/containerStore'
import { splitContainerCommand } from '../utils/containerCommand'
import type { ContainerCreateOptions } from '../types/container'

const props = defineProps<{ modelValue: boolean; tabId: string; initialImage?: string }>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void }>()

const { t } = useI18n()
const store = useContainerStore()

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

interface PortRow { hostPort: string; containerPort: string; protocol: string }

const restartOptions = ['no', 'always', 'unless-stopped', 'on-failure']

const form = reactive({
  image: '',
  name: '',
  ports: [] as PortRow[],
  network: '',
  mounts: [] as { name: string; path: string; ro: boolean }[],
  volumes: [] as string[],
  env: [] as string[],
  restart: 'no',
  command: '',
  interactive: false,
  tty: false,
})
const session = computed(() => store.sessions[props.tabId])
const supportsTerminalOptions = computed(() => !!session.value?.caps?.terminalOptions)
const creating = ref(false)
const imageError = ref('')
const portErrors = ref<boolean[]>([])

watch(() => props.modelValue, (v) => { if (v) resetForm() })

function resetForm() {
  form.image = props.initialImage || ''
  form.name = ''
  form.ports = []
  form.volumes = []
  form.mounts = []
  form.network = ''
  void store.loadResources(props.tabId, 'network')
  void store.loadResources(props.tabId, 'volume')
  form.env = []
  form.restart = 'no'
  form.command = ''
  form.interactive = false
  form.tty = false
  imageError.value = ''
  portErrors.value = []
}

function addPort() {
  form.ports.push({ hostPort: '', containerPort: '', protocol: 'tcp' })
  portErrors.value.push(false)
}
function removePort(i: number) {
  form.ports.splice(i, 1)
  portErrors.value.splice(i, 1)
}

function portRowInvalid(p: PortRow): boolean {
  const h = p.hostPort.trim()
  const c = p.containerPort.trim()
  if (!h && !c) return false
  return !/^\d+$/.test(h) || !/^\d+$/.test(c)
}

function buildOptions(): ContainerCreateOptions {
  const command = splitContainerCommand(form.command)
  if (!command) throw new Error(t('container.invalidCommand'))
  if (form.mounts.some(m => !m.name || !m.path.startsWith('/') || m.path.includes(':'))) {
    throw new Error(t('container.invalidMount'))
  }
  return {
    image: form.image.trim(),
    interactive: supportsTerminalOptions.value && form.interactive,
    tty: supportsTerminalOptions.value && form.tty,
    name: form.name.trim(),
    ports: form.ports.filter(p => p.hostPort.trim() && p.containerPort.trim())
      .map(p => ({ hostPort: p.hostPort.trim(), containerPort: p.containerPort.trim(), protocol: p.protocol || 'tcp' })),
    network: form.network,
    volumes: form.volumes.map(v => v.trim()).filter(Boolean)
      .concat(form.mounts.map(m => m.name + ':' + m.path + (m.ro ? ':ro' : ''))),
    env: form.env.map(e => e.trim()).filter(Boolean),
    restart: form.restart,
    command,
  }
}

async function onSubmit() {
  if (!form.image.trim()) {
    imageError.value = t('container.createDialog.imageRequired')
    ElMessage.error(t('container.createDialog.imageRequired'))
    return
  }
  portErrors.value = form.ports.map(portRowInvalid)
  if (portErrors.value.some(Boolean)) {
    ElMessage.error(t('container.createDialog.portInvalid'))
    return
  }
  creating.value = true
  try {
    await store.createContainer(props.tabId, buildOptions())
    ElMessage.success(t('container.createDialog.created'))
    visible.value = false
  } catch (e: any) {
    ElMessage.error(e?.message || String(e))
  } finally {
    creating.value = false
  }
}
</script>

<style scoped>
.rows {
  display: flex;
  flex-direction: column;
  gap: 0.375rem;
  width: 100%;
}

.row {
  display: flex;
  align-items: center;
  gap: 0.375rem;
}

.row-sep {
  color: var(--text-muted);
  flex-shrink: 0;
}

.port-input {
  width: 6.875rem;
}

.proto-select {
  width: 5.625rem;
}

.restart-select {
  width: 11.25rem;
}

.row-error :deep(.el-input__wrapper) {
  box-shadow: 0 0 0 1px var(--el-color-danger) inset;
}
</style>
