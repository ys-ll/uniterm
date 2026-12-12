/**
 * Per-file-type icon + color for file listings (FileList rows), mirroring
 * the common file-manager convention: every recognizable type gets a
 * distinct glyph tinted with its ecosystem's brand hue, everything else
 * falls back to the neutral file glyph.
 *
 * Colors are standard palette hexes (fixed across themes, independent of the
 * theme variables — file-type hues read the same in dark/light, like
 * Finder/VS Code badge colors). Icon names verified against @lucide/vue's
 * icon set (this version has no FileJson/FileAudio — json maps to FileCode,
 * audio to Music).
 */
import type { Component } from 'vue'
import {
  AppWindow,
  Binary,
  Box,
  Calendar,
  Clock,
  Container,
  Database,
  File,
  FileArchive,
  FileCode,
  FileCog,
  FileDiff,
  FileImage,
  FileKey,
  FileLock,
  FileSpreadsheet,
  FileTerminal,
  FileText,
  FileVideoCamera,
  Folder,
  GitBranch,
  Hammer,
  HardDrive,
  Mail,
  Magnet,
  Music,
  Package,
  Presentation,
  Scale,
  Type,
} from '@lucide/vue'

export interface FileTypeVisual {
  icon: Component
  color: string
}

// Standard palette (Material hues + the JS brand yellow) — stable across
// themes, recognizable as the usual file-type badge colors.
const BLUE = '#2196f3'
const GREEN = '#4caf50'
const AMBER = '#ff9800'
const YELLOW = '#f7df1e'
const VIOLET = '#9c27b0'
const RED = '#f44336'
const MUTED = '#9e9e9e'

/** Exact-basename rules (lowercased), checked before extensions. */
const NAME_RULES: Array<{ match: (name: string) => boolean; visual: FileTypeVisual }> = [
  // Git plumbing files → branch glyph, git's orange
  { match: (n) => ['.gitignore', '.gitattributes', '.gitmodules', '.gitconfig'].includes(n), visual: { icon: GitBranch, color: AMBER } },
  // Docker: Dockerfile(+variants), compose stacks, .dockerignore
  { match: (n) => n.startsWith('dockerfile') || n.startsWith('docker-compose') || (n.startsWith('compose.') && /\.(yaml|yml)$/.test(n)), visual: { icon: Container, color: BLUE } },
  { match: (n) => n === '.dockerignore', visual: { icon: Container, color: BLUE } },
  // Node ecosystems: manifest green, lockfiles keyed per manager
  { match: (n) => n === 'package.json', visual: { icon: Package, color: GREEN } },
  { match: (n) => n === 'package-lock.json' || n === 'yarn.lock' || n === 'bun.lock' || n === 'bun.lockb', visual: { icon: FileLock, color: BLUE } },
  { match: (n) => n === 'pnpm-lock.yaml' || n === 'pnpm-workspace.yaml', visual: { icon: FileLock, color: AMBER } },
  // Licenses → the scales, red
  { match: (n) => n === 'license' || n === 'licence' || n.startsWith('license.'), visual: { icon: Scale, color: RED } },
  // Build tools
  { match: (n) => n === 'makefile' || n === 'gnumakefile', visual: { icon: Hammer, color: AMBER } },
  { match: (n) => n === 'crontab', visual: { icon: Clock, color: AMBER } },
  // Env/secret files → key, green
  { match: (n) => n === '.env' || n.startsWith('.env.'), visual: { icon: FileKey, color: GREEN } },
  // CI / build / VM tool entrypoints
  { match: (n) => ['cmakelists.txt', 'jenkinsfile', 'vagrantfile'].includes(n), visual: { icon: FileCog, color: AMBER } },
  // Go workspace files
  { match: (n) => n === 'go.mod' || n === 'go.sum', visual: { icon: FileCode, color: GREEN } },
  // Ruby / PHP / Rust manifests and their lockfiles
  { match: (n) => n === 'gemfile' || n === 'composer.json', visual: { icon: Package, color: RED } },
  { match: (n) => n === 'gemfile.lock' || n === 'composer.lock' || n === 'cargo.lock', visual: { icon: FileLock, color: AMBER } },
  // Python env manifests
  { match: (n) => n === 'pipfile' || n === 'requirements.txt' || n === 'pyproject.toml', visual: { icon: FileCog, color: BLUE } },
  // Shell rc dotfiles
  { match: (n) => ['.bashrc', '.zshrc', '.profile', '.bash_profile', '.bash_logout'].includes(n), visual: { icon: FileTerminal, color: GREEN } },
  // Generic *.rc config dotfiles (.npmrc, .eslintrc, .prettierrc, ...)
  { match: (n) => n.startsWith('.') && n.endsWith('rc'), visual: { icon: FileCog, color: AMBER } },
  // Apache
  { match: (n) => n === '.htaccess' || n === '.htpasswd', visual: { icon: FileCog, color: AMBER } },
]

/** Extension rules (lowercased, without the dot). */
const EXT_RULES: Record<string, FileTypeVisual> = {
  // Markup / docs
  md: { icon: FileText, color: BLUE },
  markdown: { icon: FileText, color: BLUE },
  txt: { icon: FileText, color: MUTED },
  log: { icon: FileText, color: MUTED },
  out: { icon: FileText, color: MUTED },
  pdf: { icon: FileText, color: RED },
  rst: { icon: FileText, color: BLUE },
  adoc: { icon: FileText, color: BLUE },
  tex: { icon: FileText, color: BLUE },
  srt: { icon: FileText, color: VIOLET },
  ass: { icon: FileText, color: VIOLET },
  ssa: { icon: FileText, color: VIOLET },
  vtt: { icon: FileText, color: VIOLET },
  diff: { icon: FileDiff, color: AMBER },
  patch: { icon: FileDiff, color: AMBER },

  // Office documents
  doc: { icon: FileText, color: BLUE },
  docx: { icon: FileText, color: BLUE },
  rtf: { icon: FileText, color: BLUE },
  odt: { icon: FileText, color: BLUE },
  xls: { icon: FileSpreadsheet, color: GREEN },
  xlsx: { icon: FileSpreadsheet, color: GREEN },
  ods: { icon: FileSpreadsheet, color: GREEN },
  csv: { icon: FileSpreadsheet, color: GREEN },
  tsv: { icon: FileSpreadsheet, color: GREEN },
  ppt: { icon: Presentation, color: AMBER },
  pptx: { icon: Presentation, color: AMBER },
  odp: { icon: Presentation, color: AMBER },
  // WPS Office (Kingsoft): Writer / Spreadsheets / Presentation
  wps: { icon: FileText, color: BLUE },
  et: { icon: FileSpreadsheet, color: GREEN },
  dps: { icon: Presentation, color: AMBER },

  // Scripts & languages
  js: { icon: FileCode, color: YELLOW },
  mjs: { icon: FileCode, color: YELLOW },
  cjs: { icon: FileCode, color: YELLOW },
  jsx: { icon: FileCode, color: YELLOW },
  ts: { icon: FileCode, color: BLUE },
  mts: { icon: FileCode, color: BLUE },
  cts: { icon: FileCode, color: BLUE },
  tsx: { icon: FileCode, color: BLUE },
  vue: { icon: FileCode, color: GREEN },
  py: { icon: FileCode, color: BLUE },
  go: { icon: FileCode, color: GREEN },
  rs: { icon: FileCode, color: AMBER },
  java: { icon: FileCode, color: RED },
  rb: { icon: FileCode, color: RED },
  php: { icon: FileCode, color: VIOLET },
  c: { icon: FileCode, color: BLUE },
  h: { icon: FileCode, color: BLUE },
  cpp: { icon: FileCode, color: BLUE },
  hpp: { icon: FileCode, color: BLUE },
  cs: { icon: FileCode, color: GREEN },
  swift: { icon: FileCode, color: AMBER },
  kt: { icon: FileCode, color: VIOLET },
  kts: { icon: FileCode, color: VIOLET },
  scala: { icon: FileCode, color: RED },
  dart: { icon: FileCode, color: BLUE },
  lua: { icon: FileCode, color: BLUE },
  pl: { icon: FileCode, color: BLUE },
  pm: { icon: FileCode, color: BLUE },
  r: { icon: FileCode, color: BLUE },
  jl: { icon: FileCode, color: VIOLET },
  hs: { icon: FileCode, color: VIOLET },
  ex: { icon: FileCode, color: VIOLET },
  exs: { icon: FileCode, color: VIOLET },
  erl: { icon: FileCode, color: RED },
  clj: { icon: FileCode, color: GREEN },
  cljs: { icon: FileCode, color: GREEN },
  edn: { icon: FileCode, color: GREEN },
  groovy: { icon: FileCode, color: GREEN },
  gradle: { icon: FileCode, color: GREEN },
  m: { icon: FileCode, color: BLUE },
  mm: { icon: FileCode, color: BLUE },
  sol: { icon: FileCode, color: BLUE },
  asm: { icon: FileCode, color: MUTED },
  s: { icon: FileCode, color: MUTED },
  sh: { icon: FileTerminal, color: GREEN },
  bash: { icon: FileTerminal, color: GREEN },
  zsh: { icon: FileTerminal, color: GREEN },
  fish: { icon: FileTerminal, color: GREEN },
  bat: { icon: FileTerminal, color: GREEN },
  cmd: { icon: FileTerminal, color: GREEN },
  ps1: { icon: FileTerminal, color: BLUE },

  // Config / data
  json: { icon: FileCode, color: YELLOW },
  jsonc: { icon: FileCode, color: YELLOW },
  yaml: { icon: FileCog, color: AMBER },
  yml: { icon: FileCog, color: AMBER },
  toml: { icon: FileCog, color: AMBER },
  ini: { icon: FileCog, color: AMBER },
  conf: { icon: FileCog, color: AMBER },
  xml: { icon: FileCode, color: AMBER },
  html: { icon: FileCode, color: AMBER },
  htm: { icon: FileCode, color: AMBER },
  css: { icon: FileCode, color: VIOLET },
  scss: { icon: FileCode, color: VIOLET },
  less: { icon: FileCode, color: VIOLET },
  sql: { icon: FileCode, color: BLUE },
  cfg: { icon: FileCog, color: AMBER },
  properties: { icon: FileCog, color: AMBER },
  plist: { icon: FileCog, color: AMBER },
  reg: { icon: FileCog, color: AMBER },
  tf: { icon: FileCog, color: VIOLET },
  tfvars: { icon: FileCog, color: VIOLET },
  hcl: { icon: FileCog, color: VIOLET },
  graphql: { icon: FileCode, color: VIOLET },
  gql: { icon: FileCode, color: VIOLET },
  proto: { icon: FileCode, color: BLUE },
  pem: { icon: FileKey, color: AMBER },
  key: { icon: FileKey, color: AMBER },
  crt: { icon: FileKey, color: AMBER },
  cer: { icon: FileKey, color: AMBER },
  pub: { icon: FileKey, color: GREEN },
  gpg: { icon: FileKey, color: AMBER },
  asc: { icon: FileKey, color: AMBER },
  jks: { icon: FileKey, color: AMBER },
  p12: { icon: FileKey, color: AMBER },
  pfx: { icon: FileKey, color: AMBER },

  // Media
  png: { icon: FileImage, color: VIOLET },
  jpg: { icon: FileImage, color: VIOLET },
  jpeg: { icon: FileImage, color: VIOLET },
  gif: { icon: FileImage, color: VIOLET },
  svg: { icon: FileImage, color: VIOLET },
  webp: { icon: FileImage, color: VIOLET },
  ico: { icon: FileImage, color: VIOLET },
  bmp: { icon: FileImage, color: VIOLET },
  mp3: { icon: Music, color: GREEN },
  wav: { icon: Music, color: GREEN },
  flac: { icon: Music, color: GREEN },
  ogg: { icon: Music, color: GREEN },
  m4a: { icon: Music, color: GREEN },
  mp4: { icon: FileVideoCamera, color: RED },
  mkv: { icon: FileVideoCamera, color: RED },
  mov: { icon: FileVideoCamera, color: RED },
  avi: { icon: FileVideoCamera, color: RED },
  webm: { icon: FileVideoCamera, color: RED },

  // Design / raw camera files
  psd: { icon: FileImage, color: VIOLET },
  ai: { icon: FileImage, color: VIOLET },
  sketch: { icon: FileImage, color: VIOLET },
  fig: { icon: FileImage, color: VIOLET },
  xd: { icon: FileImage, color: VIOLET },
  raw: { icon: FileImage, color: VIOLET },
  cr2: { icon: FileImage, color: VIOLET },
  nef: { icon: FileImage, color: VIOLET },
  arw: { icon: FileImage, color: VIOLET },
  dng: { icon: FileImage, color: VIOLET },

  // Archives
  zip: { icon: FileArchive, color: AMBER },
  tar: { icon: FileArchive, color: AMBER },
  gz: { icon: FileArchive, color: AMBER },
  tgz: { icon: FileArchive, color: AMBER },
  bz2: { icon: FileArchive, color: AMBER },
  xz: { icon: FileArchive, color: AMBER },
  zst: { icon: FileArchive, color: AMBER },
  lz4: { icon: FileArchive, color: AMBER },
  br: { icon: FileArchive, color: AMBER },
  z: { icon: FileArchive, color: AMBER },
  '7z': { icon: FileArchive, color: AMBER },
  rar: { icon: FileArchive, color: AMBER },
  cab: { icon: FileArchive, color: AMBER },
  jar: { icon: FileArchive, color: AMBER },
  war: { icon: FileArchive, color: AMBER },
  apk: { icon: FileArchive, color: GREEN },
  iso: { icon: FileArchive, color: VIOLET },
  dmg: { icon: FileArchive, color: VIOLET },
  deb: { icon: FileArchive, color: RED },
  rpm: { icon: FileArchive, color: RED },

  // Databases & data files
  db: { icon: Database, color: VIOLET },
  sqlite: { icon: Database, color: VIOLET },
  sqlite3: { icon: Database, color: VIOLET },
  accdb: { icon: Database, color: VIOLET },
  mdb: { icon: Database, color: VIOLET },
  parquet: { icon: Database, color: BLUE },
  h5: { icon: Database, color: BLUE },
  hdf5: { icon: Database, color: BLUE },
  npz: { icon: Database, color: BLUE },
  pkl: { icon: Database, color: BLUE },
  pickle: { icon: Database, color: BLUE },
  feather: { icon: Database, color: BLUE },
  ipynb: { icon: FileCode, color: GREEN },

  // Binaries & disk images
  exe: { icon: AppWindow, color: AMBER },
  msi: { icon: AppWindow, color: AMBER },
  appimage: { icon: AppWindow, color: AMBER },
  dll: { icon: Binary, color: MUTED },
  so: { icon: Binary, color: MUTED },
  dylib: { icon: Binary, color: MUTED },
  bin: { icon: Binary, color: MUTED },
  o: { icon: Binary, color: MUTED },
  a: { icon: Binary, color: MUTED },
  lib: { icon: Binary, color: MUTED },
  wasm: { icon: Binary, color: MUTED },
  class: { icon: Binary, color: MUTED },
  vhd: { icon: HardDrive, color: VIOLET },
  qcow2: { icon: HardDrive, color: VIOLET },
  img: { icon: HardDrive, color: VIOLET },
  wim: { icon: HardDrive, color: VIOLET },

  // Fonts
  ttf: { icon: Type, color: VIOLET },
  otf: { icon: Type, color: VIOLET },
  woff: { icon: Type, color: VIOLET },
  woff2: { icon: Type, color: VIOLET },
  eot: { icon: Type, color: VIOLET },

  // 3D models
  obj: { icon: Box, color: VIOLET },
  stl: { icon: Box, color: VIOLET },
  glb: { icon: Box, color: VIOLET },
  gltf: { icon: Box, color: VIOLET },
  fbx: { icon: Box, color: VIOLET },
  blend: { icon: Box, color: VIOLET },
  dae: { icon: Box, color: VIOLET },

  // Misc
  eml: { icon: Mail, color: BLUE },
  msg: { icon: Mail, color: BLUE },
  ics: { icon: Calendar, color: GREEN },
  torrent: { icon: Magnet, color: VIOLET },
  m3u: { icon: Music, color: GREEN },
  m3u8: { icon: Music, color: GREEN },
}

const DIR_VISUAL: FileTypeVisual = { icon: Folder, color: AMBER }
const FALLBACK_VISUAL: FileTypeVisual = { icon: File, color: MUTED }

/**
 * Icon + color for a listing row. Directories get the amber folder; symlink
 * handling stays with the caller (FileList renders a dedicated link glyph).
 */
export function rowTypeVisual(row: { name: string; isDir: boolean }): FileTypeVisual {
  if (row.isDir) return DIR_VISUAL
  const name = row.name.toLowerCase()
  for (const rule of NAME_RULES) {
    if (rule.match(name)) return rule.visual
  }
  const dot = name.lastIndexOf('.')
  if (dot > 0) {
    const ext = name.slice(dot + 1)
    const byExt = EXT_RULES[ext]
    if (byExt) return byExt
  }
  return FALLBACK_VISUAL
}
