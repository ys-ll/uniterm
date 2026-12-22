<template>
  <div class="pane">
    <div class="pane-toolbar">
      <el-radio-group v-model="mode" size="small">
        <el-radio-button value="compress">{{ t('tools.imgModeCompress') }}</el-radio-button>
        <el-radio-button value="resize">{{ t('tools.imgModeResize') }}</el-radio-button>
        <el-radio-button value="format">{{ t('tools.imgModeFormat') }}</el-radio-button>
        <el-radio-button value="batch">{{ t('tools.imgModeBatch') }}</el-radio-button>
      </el-radio-group>
      <div class="toolbar-actions">
        <el-button size="small" :loading="encoding" @click="openPicker">{{ t('tools.imgSelect') }}</el-button>
      </div>
    </div>

    <input
      ref="pickerRef"
      type="file"
      accept="image/jpeg,image/png,image/webp,image/gif,image/bmp,image/avif"
      :multiple="mode === 'batch'"
      class="img-hidden-input"
      @change="onPicked"
    />

    <template v-if="mode !== 'batch'">
      <div class="img-grid">
        <div class="img-panel">
          <span class="pane-label">{{ t('tools.imgOriginal') }}</span>
          <div class="img-drop" @click="openPicker" @dragover.prevent="dragging = true" @dragleave="dragging = false" @drop.prevent="onDrop">
            <img v-if="sourceUrl" :src="sourceUrl" alt="source" />
            <div v-else class="img-placeholder">
              <span>{{ t('tools.imgDrop') }}</span>
              <small>{{ t('tools.imgEmptySub') }}</small>
            </div>
          </div>
          <div class="img-meta">{{ sourceMeta }}</div>
        </div>

        <div class="img-panel">
          <span class="pane-label">{{ t('tools.imgResult') }}</span>
          <div class="img-drop">
            <img v-if="resultUrl" :src="resultUrl" alt="result" />
            <div v-else class="img-placeholder"><span>{{ t('tools.imgEmpty') }}</span></div>
          </div>
          <div class="img-stats">
            <div class="img-stat"><span>{{ t('tools.imgOriginalSize') }}</span><b>{{ formatBytes(sourceSize) }}</b></div>
            <div class="img-stat"><span>{{ t('tools.imgCompressedSize') }}</span><b>{{ formatBytes(resultSize) }}</b></div>
            <div class="img-stat"><span>{{ t('tools.imgSaved') }}</span><b>{{ savedText }}</b></div>
          </div>
        </div>
      </div>

      <div class="pane-subtoolbar">
        <span class="pane-label">{{ t('tools.imgParams') }}</span>
        <el-button size="small" text @click="resetParams">{{ t('tools.imgReset') }}</el-button>
      </div>

      <div class="img-controls">
        <div class="img-row">
          <label>{{ t('tools.imgFormat') }}</label>
          <el-select v-model="outputMime" size="small" class="img-select">
            <el-option v-for="option in FORMAT_OPTIONS" :key="option.mime" :label="option.label" :value="option.mime" />
          </el-select>
        </div>

        <template v-if="mode === 'compress'">
          <div class="img-row">
            <label>{{ t('tools.imgQuality') }}</label>
            <el-slider v-model="quality" :min="10" :max="95" class="img-slider" />
            <span class="img-value">{{ quality }}%</span>
          </div>
          <div class="img-row">
            <label>{{ t('tools.imgMaxWidth') }}</label>
            <el-input-number v-model="maxWidth" :min="1" :max="20000" size="small" controls-position="right" class="img-number" />
            <span class="img-value">px</span>
          </div>
          <div class="img-row">
            <label>{{ t('tools.imgStripMeta') }}</label>
            <el-switch v-model="stripMeta" size="small" />
          </div>
        </template>

        <template v-else-if="mode === 'resize'">
          <div class="img-row">
            <label>{{ t('tools.imgResizeMode') }}</label>
            <el-select v-model="resizeMode" size="small" class="img-select">
              <el-option :label="t('tools.imgResizeMaxEdge')" value="maxEdge" />
              <el-option :label="t('tools.imgResizeWidth')" value="width" />
              <el-option :label="t('tools.imgResizeHeight')" value="height" />
              <el-option :label="t('tools.imgResizeScale')" value="scale" />
            </el-select>
          </div>
          <div class="img-row">
            <label>{{ t('tools.imgResizeTarget') }}</label>
            <el-input-number v-model="resizeValue" :min="1" :max="20000" size="small" controls-position="right" class="img-number" />
            <span class="img-value">{{ resizeMode === 'scale' ? '%' : 'px' }}</span>
          </div>
          <div v-if="resizeMode === 'width' || resizeMode === 'height'" class="img-row">
            <label>{{ t('tools.imgKeepAspect') }}</label>
            <el-switch v-model="keepAspect" size="small" />
          </div>
          <div v-if="!keepAspect && resizeMode === 'width'" class="img-row">
            <label>{{ t('tools.imgTargetHeight') }}</label>
            <el-input-number v-model="targetHeight" :min="1" :max="20000" size="small" controls-position="right" class="img-number" />
          </div>
          <div v-if="!keepAspect && resizeMode === 'height'" class="img-row">
            <label>{{ t('tools.imgTargetWidth') }}</label>
            <el-input-number v-model="targetWidth" :min="1" :max="20000" size="small" controls-position="right" class="img-number" />
          </div>
        </template>

        <template v-else>
          <div class="img-row">
            <label>{{ t('tools.imgBgFill') }}</label>
            <el-select v-model="background" size="small" class="img-select">
              <el-option :label="t('tools.imgBgWhite')" value="white" />
              <el-option :label="t('tools.imgBgTransparent')" value="transparent" />
            </el-select>
          </div>
          <div class="img-note">{{ t('tools.imgFormatHint') }}</div>
        </template>
      </div>

      <div v-if="error" class="error-line">{{ error }}</div>
      <div v-if="notice" class="img-notice">{{ notice }}</div>

      <div class="toolbar-actions">
        <el-button size="small" type="primary" :disabled="!result" @click="saveResult">{{ t('tools.imgDownload') }}</el-button>
      </div>
    </template>

    <template v-else>
      <div class="pane-subtoolbar">
        <span class="pane-label">{{ t('tools.imgBatchQueue') }} · {{ batch.length }}</span>
        <div class="toolbar-actions">
          <el-button size="small" @click="openPicker">{{ t('tools.imgBatchAdd') }}</el-button>
          <el-button size="small" :disabled="!batch.length" @click="clearBatch">{{ t('tools.imgBatchClear') }}</el-button>
          <el-button size="small" type="primary" :loading="encoding" :disabled="!batch.length" @click="compressBatch">
            {{ t('tools.imgBatchCompressAll') }}
          </el-button>
        </div>
      </div>

      <div class="img-controls">
        <div class="img-row">
          <label>{{ t('tools.imgFormat') }}</label>
          <el-select v-model="outputMime" size="small" class="img-select">
            <el-option v-for="option in FORMAT_OPTIONS" :key="option.mime" :label="option.label" :value="option.mime" />
          </el-select>
        </div>
        <div class="img-row">
          <label>{{ t('tools.imgQuality') }}</label>
          <el-slider v-model="quality" :min="10" :max="95" class="img-slider" />
          <span class="img-value">{{ quality }}%</span>
        </div>
        <div class="img-row">
          <label>{{ t('tools.imgMaxWidth') }}</label>
          <el-input-number v-model="maxWidth" :min="1" :max="20000" size="small" controls-position="right" class="img-number" />
          <span class="img-value">px</span>
        </div>
      </div>

      <div v-if="batch.length" class="img-batch">
        <div v-for="item in batch" :key="item.id" class="img-batch-row">
          <img v-if="item.resultUrl" :src="item.resultUrl" class="img-thumb" alt="thumb" />
          <span v-else class="img-thumb img-thumb-empty" />
          <span class="img-batch-name" :title="item.name">{{ item.name }}</span>
          <span class="img-batch-size">{{ formatBytes(item.originalSize) }}</span>
          <span class="img-batch-arrow">→</span>
          <span class="img-batch-size">{{ item.status === 'done' ? formatBytes(item.outputSize) : '—' }}</span>
          <span class="img-batch-status" :class="item.status">{{ batchStatus(item.status) }}</span>
          <el-button size="small" :disabled="item.status !== 'done'" @click="saveBatchItem(item)">{{ t('tools.imgDownload') }}</el-button>
          <el-button size="small" text @click="removeBatchItem(item.id)">×</el-button>
        </div>
      </div>
      <div v-else class="img-placeholder img-placeholder-wide">
        <span>{{ t('tools.imgEmpty') }}</span>
        <small>{{ t('tools.imgEmptySub') }}</small>
      </div>

      <div v-if="error" class="error-line">{{ error }}</div>
      <div class="toolbar-actions">
        <el-button size="small" type="primary" :disabled="!finishedCount" @click="saveBatchAll">
          {{ t('tools.imgDownloadAll') }} ({{ finishedCount }})
        </el-button>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from '../../i18n'
import { SaveFileDialogFiltered, WriteFileBase64 } from '../../../bindings/github.com/ys-ll/uniterm/app'
import {
  FORMAT_OPTIONS,
  bytesToBase64,
  formatBytes,
  isSupportedImage,
  outputFileName,
  qualityToRatio,
  resizeDimensions,
  scaledDimensions,
  savingsPercent,
  type Dimensions,
  type ImageMime,
  type ResizeMode,
} from '../../utils/imageTool'

const { t } = useI18n()

type Mode = 'compress' | 'resize' | 'format' | 'batch'
type Background = 'white' | 'transparent'
type ItemStatus = 'pending' | 'done' | 'failed'

interface Encoded {
  blob: Blob
  url: string
  width: number
  height: number
  originalSize: number
  outputSize: number
  fileName: string
}

interface DecodedImage {
  width: number
  height: number
  draw: (ctx: CanvasRenderingContext2D, width: number, height: number) => void
  close?: () => void
}

interface BatchItem {
  id: string
  name: string
  file: File
  originalSize: number
  resultUrl: string
  outputSize: number
  status: ItemStatus
  result?: Encoded
}

let idSeq = 0
const nextId = () => `img-${Date.now()}-${idSeq++}`

const mode = ref<Mode>('compress')
const pickerRef = ref<HTMLInputElement>()
const dragging = ref(false)
const encoding = ref(false)
const error = ref('')
const notice = ref('')

const outputMime = ref<ImageMime>('image/jpeg')
const quality = ref(75)
const maxWidth = ref(1920)
const stripMeta = ref(true)
const resizeMode = ref<ResizeMode>('maxEdge')
const resizeValue = ref(1920)
const keepAspect = ref(true)
const targetHeight = ref(1080)
const targetWidth = ref(1920)
const background = ref<Background>('white')

const sourceFile = ref<File | null>(null)
const sourceUrl = ref('')
const sourceSize = ref(0)
const sourceDims = ref<Dimensions>({ width: 0, height: 0 })
const result = ref<Encoded | null>(null)
const resultUrl = computed(() => result.value?.url ?? '')
const resultSize = computed(() => result.value?.outputSize ?? 0)
const savedText = computed(() => {
  if (!sourceSize.value || !resultSize.value) return '—'
  return `${savingsPercent(sourceSize.value, resultSize.value)}%`
})
const sourceMeta = computed(() => {
  if (!sourceFile.value) return t('tools.imgEmpty')
  const { width, height } = sourceDims.value
  return `${sourceFile.value.name} · ${width} × ${height} · ${formatBytes(sourceSize.value)}`
})

const batch = ref<BatchItem[]>([])
const finishedCount = computed(() => batch.value.filter(item => item.status === 'done').length)

function batchStatus(status: ItemStatus): string {
  if (status === 'done') return t('tools.imgBatchDone')
  if (status === 'failed') return t('tools.imgBatchFailed')
  return '…'
}

function revokeEncoded(encoded: Encoded | null) {
  if (encoded?.url) URL.revokeObjectURL(encoded.url)
}

function resetParams() {
  outputMime.value = 'image/jpeg'
  quality.value = 75
  maxWidth.value = 1920
  stripMeta.value = true
  resizeMode.value = 'maxEdge'
  resizeValue.value = 1920
  keepAspect.value = true
  background.value = 'white'
}

function openPicker() {
  error.value = ''
  pickerRef.value?.click()
}

function onPicked(event: Event) {
  const input = event.target as HTMLInputElement
  const files = Array.from(input.files ?? [])
  input.value = ''
  if (!files.length) return
  if (mode.value === 'batch') {
    addBatchFiles(files)
  } else {
    loadSource(files[0])
  }
}

function onDrop(event: DragEvent) {
  dragging.value = false
  const files = Array.from(event.dataTransfer?.files ?? [])
  if (!files.length) return
  if (mode.value === 'batch') {
    addBatchFiles(files)
  } else {
    loadSource(files[0])
  }
}

function onPaste(event: ClipboardEvent) {
  if (mode.value === 'batch') return
  const files = Array.from(event.clipboardData?.files ?? []).filter(file => isSupportedImage(file.type))
  if (files.length) loadSource(files[0])
}

function loadSource(file: File) {
  if (!isSupportedImage(file.type)) {
    error.value = t('tools.imgUnsupported')
    return
  }
  revokeEncoded(result.value)
  if (sourceUrl.value) URL.revokeObjectURL(sourceUrl.value)
  result.value = null
  error.value = ''
  notice.value = file.type === 'image/gif' ? t('tools.imgGifHint') : ''
  sourceFile.value = file
  sourceSize.value = file.size
  sourceUrl.value = URL.createObjectURL(file)
  void encodeCurrent(file)
}

async function decodeImage(file: Blob): Promise<DecodedImage> {
  if (typeof createImageBitmap === 'function') {
    const bitmap = await createImageBitmap(file)
    return {
      width: bitmap.width,
      height: bitmap.height,
      draw: (ctx, width, height) => ctx.drawImage(bitmap, 0, 0, width, height),
      close: () => bitmap.close(),
    }
  }
  return new Promise((resolve, reject) => {
    const url = URL.createObjectURL(file)
    const image = new Image()
    image.onload = () => {
      resolve({
        width: image.naturalWidth,
        height: image.naturalHeight,
        draw: (ctx, width, height) => ctx.drawImage(image, 0, 0, width, height),
      })
      URL.revokeObjectURL(url)
    }
    image.onerror = () => {
      URL.revokeObjectURL(url)
      reject(new Error('decode failed'))
    }
    image.src = url
  })
}

function targetDimensions(decoded: DecodedImage): Dimensions {
  if (mode.value === 'compress' || mode.value === 'batch') {
    return scaledDimensions(decoded.width, decoded.height, maxWidth.value)
  }
  if (mode.value === 'resize') {
    return resizeDimensions(decoded.width, decoded.height, {
      mode: resizeMode.value,
      value: resizeValue.value,
      keepAspect: keepAspect.value,
      targetHeight: targetHeight.value,
      targetWidth: targetWidth.value,
    })
  }
  return { width: decoded.width, height: decoded.height }
}

async function encodeImage(file: File, updateSourceDims = true): Promise<Encoded> {
  const decoded = await decodeImage(file)
  try {
    if (updateSourceDims) sourceDims.value = { width: decoded.width, height: decoded.height }
    const dims = targetDimensions(decoded)
    const mime = outputMime.value
    const canKeepOriginal = mode.value === 'compress' && !stripMeta.value
      && file.type === mime && decoded.width <= maxWidth.value && quality.value >= 95

    if (canKeepOriginal) {
      return {
        blob: file,
        url: URL.createObjectURL(file),
        width: decoded.width,
        height: decoded.height,
        originalSize: file.size,
        outputSize: file.size,
        fileName: outputFileName(file.name, mime),
      }
    }

    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, dims.width)
    canvas.height = Math.max(1, dims.height)
    const ctx = canvas.getContext('2d')
    if (!ctx) throw new Error('canvas unavailable')
    // JPEG has no alpha channel, so always composite over white. For PNG/WebP
    // the background option decides whether transparency is preserved.
    if (mime === 'image/jpeg' || background.value === 'white') {
      ctx.fillStyle = '#ffffff'
      ctx.fillRect(0, 0, canvas.width, canvas.height)
    }
    decoded.draw(ctx, canvas.width, canvas.height)

    const blob = await new Promise<Blob>((resolve, reject) => {
      canvas.toBlob(
        encoded => encoded ? resolve(encoded) : reject(new Error('encode failed')),
        mime,
        qualityToRatio(quality.value),
      )
    })
    return {
      blob,
      url: URL.createObjectURL(blob),
      width: canvas.width,
      height: canvas.height,
      originalSize: file.size,
      outputSize: blob.size,
      fileName: outputFileName(file.name, mime),
    }
  } finally {
    decoded.close?.()
  }
}

let encodeTimer: ReturnType<typeof setTimeout> | null = null
let encodeSeq = 0

async function encodeCurrent(file: File | null = sourceFile.value) {
  if (!file) return
  const seq = ++encodeSeq
  encoding.value = true
  error.value = ''
  try {
    const encoded = await encodeImage(file)
    if (seq !== encodeSeq) {
      revokeEncoded(encoded)
      return
    }
    revokeEncoded(result.value)
    result.value = encoded
  } catch {
    if (seq === encodeSeq) error.value = t('tools.imgDecodeError')
  } finally {
    if (seq === encodeSeq) encoding.value = false
  }
}

function scheduleReencode() {
  if (!sourceFile.value) return
  if (encodeTimer) clearTimeout(encodeTimer)
  encodeTimer = setTimeout(() => void encodeCurrent(), 250)
}

watch([outputMime, quality, maxWidth, stripMeta, resizeMode, resizeValue, keepAspect, targetHeight, targetWidth, background], scheduleReencode)

function addBatchFiles(files: File[]) {
  const supported = files.filter(file => isSupportedImage(file.type))
  if (supported.length !== files.length) notice.value = t('tools.imgUnsupported')
  for (const file of supported) {
    batch.value.push({
      id: nextId(),
      name: file.name,
      file,
      originalSize: file.size,
      resultUrl: '',
      outputSize: 0,
      status: 'pending',
    })
  }
}

function removeBatchItem(id: string) {
  const index = batch.value.findIndex(item => item.id === id)
  if (index < 0) return
  revokeEncoded(batch.value[index].result ?? null)
  batch.value.splice(index, 1)
}

function clearBatch() {
  for (const item of batch.value) revokeEncoded(item.result ?? null)
  batch.value = []
  error.value = ''
  notice.value = ''
}

async function compressBatch() {
  encoding.value = true
  error.value = ''
  for (const item of batch.value) {
    item.status = 'pending'
    revokeEncoded(item.result ?? null)
    item.resultUrl = ''
    item.outputSize = 0
    try {
      const encoded = await encodeImage(item.file, false)
      item.result = encoded
      item.resultUrl = encoded.url
      item.outputSize = encoded.outputSize
      item.status = 'done'
    } catch {
      item.status = 'failed'
    }
  }
  encoding.value = false
}

async function writeEncoded(encoded: Encoded, targetPath: string) {
  const bytes = new Uint8Array(await encoded.blob.arrayBuffer())
  await WriteFileBase64(targetPath, bytesToBase64(bytes))
}

async function saveResult() {
  const encoded = result.value
  if (!encoded) return
  try {
    const filter = FORMAT_OPTIONS.find(option => option.mime === outputMime.value)?.ext ?? 'jpg'
    const path = await SaveFileDialogFiltered(t('tools.imgSave'), encoded.fileName, 'Image', `*.${filter}`)
    if (!path) return
    await writeEncoded(encoded, path)
    ElMessage.success(t('tools.imgSaved'))
  } catch (err: any) {
    error.value = String(err?.message ?? err)
  }
}

async function saveBatchItem(item: BatchItem) {
  if (!item.result) return
  try {
    const filter = FORMAT_OPTIONS.find(option => option.mime === outputMime.value)?.ext ?? 'jpg'
    const path = await SaveFileDialogFiltered(t('tools.imgSave'), item.result.fileName, 'Image', `*.${filter}`)
    if (!path) return
    await writeEncoded(item.result, path)
    ElMessage.success(t('tools.imgSaved'))
  } catch (err: any) {
    error.value = String(err?.message ?? err)
  }
}

async function saveBatchAll() {
  const done = batch.value.filter(item => item.status === 'done' && item.result)
  if (!done.length) return
  try {
    const filter = FORMAT_OPTIONS.find(option => option.mime === outputMime.value)?.ext ?? 'jpg'
    const path = await SaveFileDialogFiltered(t('tools.imgSave'), done[0].result!.fileName, 'Image', `*.${filter}`)
    if (!path) return
    const separator = path.includes('/') ? '/' : '\\'
    const cut = Math.max(path.lastIndexOf('/'), path.lastIndexOf('\\'))
    const dir = cut >= 0 ? path.slice(0, cut) : ''
    const baseName = cut >= 0 ? path.slice(cut + 1) : path
    const stem = baseName.replace(/\.[^.]+$/, '') || 'image'
    const ext = baseName.match(/(\.[^.]+)$/)?.[1] ?? `.${filter}`

    for (let i = 0; i < done.length; i++) {
      const suffix = done.length === 1 ? '' : `-${i + 1}`
      const name = `${stem}${suffix}${ext}`
      await writeEncoded(done[i].result!, dir ? `${dir}${separator}${name}` : name)
    }
    ElMessage.success(t('tools.imgSaved'))
  } catch (err: any) {
    error.value = String(err?.message ?? err)
  }
}

onMounted(() => document.addEventListener('paste', onPaste))
onUnmounted(() => {
  document.removeEventListener('paste', onPaste)
  if (encodeTimer) clearTimeout(encodeTimer)
  revokeEncoded(result.value)
  if (sourceUrl.value) URL.revokeObjectURL(sourceUrl.value)
  for (const item of batch.value) revokeEncoded(item.result ?? null)
})
</script>
