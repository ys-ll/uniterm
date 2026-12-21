import type { Component } from 'vue'
import BrandOpenai from '../components/icons/brand/BrandOpenai.vue'
import BrandGithubcopilot from '../components/icons/brand/BrandGithubcopilot.vue'
import BrandAnthropic from '../components/icons/brand/BrandAnthropic.vue'
import BrandGooglegemini from '../components/icons/brand/BrandGooglegemini.vue'
import BrandXai from '../components/icons/brand/BrandXai.vue'
import BrandMistral from '../components/icons/brand/BrandMistral.vue'
import BrandDeepseek from '../components/icons/brand/BrandDeepseek.vue'
import BrandAlibabacloud from '../components/icons/brand/BrandAlibabacloud.vue'
import BrandZhipu from '../components/icons/brand/BrandZhipu.vue'
import BrandBaidu from '../components/icons/brand/BrandBaidu.vue'
import BrandMoonshot from '../components/icons/brand/BrandMoonshot.vue'
import BrandMinimax from '../components/icons/brand/BrandMinimax.vue'
import BrandXiaomimimo from '../components/icons/brand/BrandXiaomimimo.vue'
import BrandLongcat from '../components/icons/brand/BrandLongcat.vue'
import BrandVolcengine from '../components/icons/brand/BrandVolcengine.vue'
import BrandBytedance from '../components/icons/brand/BrandBytedance.vue'
import BrandTencent from '../components/icons/brand/BrandTencent.vue'

// Brand marks for model providers. Keys match the provider preset keys in
// SettingsTab (persisted as AIModelConfig.icon — never rename a key without
// keeping an alias for existing configs).
export const AI_BRAND_ICON_BY_KEY: Record<string, Component> = {
  openai: BrandOpenai,
  github: BrandGithubcopilot,
  anthropic: BrandAnthropic,
  google: BrandGooglegemini,
  xai: BrandXai,
  mistral: BrandMistral,
  deepseek: BrandDeepseek,
  alibaba: BrandAlibabacloud,
  zhipu: BrandZhipu,
  baidu: BrandBaidu,
  moonshot: BrandMoonshot,
  minimax: BrandMinimax,
  mimo: BrandXiaomimimo,
  longcat: BrandLongcat,
  volcengine: BrandVolcengine,
  byteplus: BrandBytedance,
  tencent: BrandTencent,
}

export const AI_BRAND_ICON_OPTIONS: { key: string; label: string; labelKey?: string }[] = [
  { key: 'openai', label: 'OpenAI' },
  { key: 'github', label: 'GitHub Copilot' },
  { key: 'anthropic', label: 'Anthropic' },
  { key: 'google', label: 'Google Gemini' },
  { key: 'xai', label: 'xAI' },
  { key: 'mistral', label: 'Mistral AI' },
  { key: 'deepseek', label: 'DeepSeek' },
  { key: 'alibaba', label: 'Alibaba Cloud', labelKey: 'settings.providerAlibaba' },
  { key: 'zhipu', label: 'Zhipu AI', labelKey: 'settings.providerZhipu' },
  { key: 'baidu', label: 'Baidu Cloud', labelKey: 'settings.providerBaidu' },
  { key: 'moonshot', label: 'Moonshot AI', labelKey: 'settings.providerMoonshot' },
  { key: 'minimax', label: 'MiniMax' },
  { key: 'mimo', label: 'Xiaomi MiMo', labelKey: 'settings.providerMimo' },
  { key: 'longcat', label: 'LongCat', labelKey: 'settings.providerLongcat' },
  { key: 'volcengine', label: 'Volcengine', labelKey: 'settings.providerVolcengine' },
  { key: 'byteplus', label: 'BytePlus' },
  { key: 'tencent', label: 'Tencent Cloud', labelKey: 'settings.providerTencent' },
]

export function aiBrandIcon(key?: string | null): Component | undefined {
  return key ? AI_BRAND_ICON_BY_KEY[key] : undefined
}
