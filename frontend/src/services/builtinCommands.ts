// Built-in command completion, a curated "what could this line continue into?"
// catalog of common commands, in the spirit of motty's offline completion
// package (internal/completion: a static command-syntax catalog plus a matcher
// that walks the tokens typed so far). The matcher answers three questions:
// the first word (which command), the next word (which subcommand), and the
// current word when it starts with "-" (which option). Anything else —
// arguments, quoted strings, unknown commands — yields nothing, because a
// static catalog has no way to prove a continuation safe.
//
// The data lives here in the frontend rather than embedded in the Go backend:
// it is small enough for the bundle and needs no code generation step.

export type LocalizedText = { en: string; zh_cn: string }

export interface BuiltinFlag {
  // Long option name, without dashes.
  name: string
  short?: string
  // Consumes a value; the matcher skips the token after it.
  value?: boolean
  desc?: LocalizedText
}

// A literal positional argument suggestion ("pods" after "kubectl get").
// Only the first positional slot is completed: after the user has committed
// one argument, anything deeper is host state (names, tags) a static catalog
// cannot know.
export interface BuiltinArg {
  text: string
  desc?: LocalizedText
}

export interface BuiltinCommand {
  name: string
  desc?: LocalizedText
  subs?: BuiltinCommand[]
  flags?: BuiltinFlag[]
  args?: BuiltinArg[]
}

export interface BuiltinCandidate {
  // The word to complete the current word into ("status", "--force").
  token: string
  // The whole line after completion ("git status"), for line-append acceptance.
  full: string
  // How many of the leading characters of token were typed by the user; the
  // rest is what accepting the row appends.
  matchLength: number
  desc?: LocalizedText
  kind: 'command' | 'subcommand' | 'flag' | 'argument'
}

const MAX_CANDIDATES = 5

// ── Shared positional-argument catalogs ──

// Resource types for kubectl get/describe/delete: the "second level" of these
// commands is not a subcommand but a literal argument.
const K8S_RESOURCES: BuiltinArg[] = [
  { text: 'pods', desc: { en: 'Pods (po)', zh_cn: 'Pod（缩写 po）' } },
  { text: 'services', desc: { en: 'Services (svc)', zh_cn: '服务（缩写 svc）' } },
  { text: 'deployments', desc: { en: 'Deployments (deploy)', zh_cn: '部署（缩写 deploy）' } },
  { text: 'replicasets', desc: { en: 'ReplicaSets (rs)', zh_cn: '副本集（缩写 rs）' } },
  { text: 'statefulsets', desc: { en: 'StatefulSets (sts)', zh_cn: '有状态副本集（缩写 sts）' } },
  { text: 'daemonsets', desc: { en: 'DaemonSets (ds)', zh_cn: '守护进程集（缩写 ds）' } },
  { text: 'nodes', desc: { en: 'Nodes (no)', zh_cn: '节点（缩写 no）' } },
  { text: 'namespaces', desc: { en: 'Namespaces (ns)', zh_cn: '命名空间（缩写 ns）' } },
  { text: 'configmaps', desc: { en: 'ConfigMaps (cm)', zh_cn: '配置字典（缩写 cm）' } },
  { text: 'secrets', desc: { en: 'Secrets', zh_cn: '密钥' } },
  { text: 'serviceaccounts', desc: { en: 'ServiceAccounts (sa)', zh_cn: '服务账号（缩写 sa）' } },
  { text: 'persistentvolumes', desc: { en: 'PersistentVolumes (pv)', zh_cn: '持久卷（缩写 pv）' } },
  { text: 'persistentvolumeclaims', desc: { en: 'PersistentVolumeClaims (pvc)', zh_cn: '持久卷声明（缩写 pvc）' } },
  { text: 'ingresses', desc: { en: 'Ingresses (ing)', zh_cn: '入口（缩写 ing）' } },
  { text: 'events', desc: { en: 'Events', zh_cn: '事件' } },
  { text: 'jobs', desc: { en: 'Jobs', zh_cn: '任务' } },
  { text: 'cronjobs', desc: { en: 'CronJobs', zh_cn: '定时任务' } },
]

export const builtinCommands: BuiltinCommand[] = [
  // ── Files ──
  {
    name: 'ls',
    desc: { en: 'List directory contents', zh_cn: '列出目录内容' },
    flags: [
      { name: 'all', short: 'a', desc: { en: 'Show hidden files', zh_cn: '显示隐藏文件' } },
      { name: 'long', short: 'l', desc: { en: 'Long listing format', zh_cn: '详细列表格式' } },
      { name: 'human-readable', short: 'h', desc: { en: 'Human-readable sizes', zh_cn: '以可读大小显示' } },
      { name: 'sort=time', short: 't', desc: { en: 'Sort by modification time', zh_cn: '按修改时间排序' } },
      { name: 'reverse', short: 'r', desc: { en: 'Reverse sort order', zh_cn: '逆序排列' } },
    ],
  },
  {
    name: 'cp',
    desc: { en: 'Copy files and directories', zh_cn: '复制文件或目录' },
    flags: [
      { name: 'recursive', short: 'r', desc: { en: 'Copy directories recursively', zh_cn: '递归复制目录' } },
      { name: 'archive', short: 'a', desc: { en: 'Archive mode, keep attributes', zh_cn: '归档模式，保留属性' } },
      { name: 'interactive', short: 'i', desc: { en: 'Prompt before overwrite', zh_cn: '覆盖前询问' } },
      { name: 'verbose', short: 'v', desc: { en: 'Explain what is done', zh_cn: '显示执行过程' } },
    ],
  },
  {
    name: 'mv',
    desc: { en: 'Move or rename files', zh_cn: '移动或重命名文件' },
    flags: [
      { name: 'interactive', short: 'i', desc: { en: 'Prompt before overwrite', zh_cn: '覆盖前询问' } },
      { name: 'force', short: 'f', desc: { en: 'Overwrite without prompt', zh_cn: '强制覆盖' } },
      { name: 'verbose', short: 'v', desc: { en: 'Explain what is done', zh_cn: '显示执行过程' } },
    ],
  },
  {
    name: 'rm',
    desc: { en: 'Remove files or directories', zh_cn: '删除文件或目录' },
    flags: [
      { name: 'recursive', short: 'r', desc: { en: 'Remove directories recursively', zh_cn: '递归删除目录' } },
      { name: 'force', short: 'f', desc: { en: 'Ignore nonexistent files', zh_cn: '忽略不存在的文件' } },
      { name: 'interactive', short: 'i', desc: { en: 'Prompt before removal', zh_cn: '删除前询问' } },
      { name: 'verbose', short: 'v', desc: { en: 'Explain what is done', zh_cn: '显示执行过程' } },
    ],
  },
  {
    name: 'mkdir',
    desc: { en: 'Create directories', zh_cn: '创建目录' },
    flags: [
      { name: 'parents', short: 'p', desc: { en: 'Create parent directories', zh_cn: '递归创建父目录' } },
      { name: 'mode', short: 'm', value: true, desc: { en: 'Set file mode', zh_cn: '设置权限' } },
      { name: 'verbose', short: 'v', desc: { en: 'Print a message per directory', zh_cn: '显示创建过程' } },
    ],
  },
  { name: 'rmdir', desc: { en: 'Remove empty directories', zh_cn: '删除空目录' }, flags: [{ name: 'parents', short: 'p' }] },
  { name: 'touch', desc: { en: 'Create empty files, update timestamps', zh_cn: '创建空文件或更新时间戳' } },
  {
    name: 'ln',
    desc: { en: 'Create links between files', zh_cn: '创建文件链接' },
    flags: [
      { name: 'symbolic', short: 's', desc: { en: 'Create a symbolic link', zh_cn: '创建符号链接' } },
      { name: 'force', short: 'f', desc: { en: 'Remove existing links', zh_cn: '移除已存在的链接' } },
    ],
  },
  {
    name: 'chmod',
    desc: { en: 'Change file permissions', zh_cn: '修改文件权限' },
    flags: [
      { name: 'recursive', short: 'R', desc: { en: 'Change files recursively', zh_cn: '递归修改' } },
      { name: 'reference', value: true, desc: { en: 'Use another file\'s mode', zh_cn: '参照其他文件的权限' } },
    ],
  },
  {
    name: 'chown',
    desc: { en: 'Change file owner and group', zh_cn: '修改文件所有者' },
    flags: [
      { name: 'recursive', short: 'R', desc: { en: 'Change files recursively', zh_cn: '递归修改' } },
      { name: 'reference', value: true },
    ],
  },
  { name: 'cat', desc: { en: 'Print file contents', zh_cn: '输出文件内容' }, flags: [{ name: 'number', short: 'n', desc: { en: 'Number all lines', zh_cn: '显示行号' } }] },
  {
    name: 'less',
    desc: { en: 'Page through a file', zh_cn: '分页查看文件' },
    flags: [
      { name: 'LINE-NUMBERS', short: 'N', desc: { en: 'Show line numbers', zh_cn: '显示行号' } },
      { name: 'ignore-case', short: 'i', desc: { en: 'Case-insensitive search', zh_cn: '搜索忽略大小写' } },
    ],
  },
  {
    name: 'head',
    desc: { en: 'Show the first lines of a file', zh_cn: '查看文件开头几行' },
    flags: [{ name: 'lines', short: 'n', value: true, desc: { en: 'Number of lines', zh_cn: '指定行数' } }],
  },
  {
    name: 'tail',
    desc: { en: 'Show the last lines of a file', zh_cn: '查看文件末尾几行' },
    flags: [
      { name: 'lines', short: 'n', value: true, desc: { en: 'Number of lines', zh_cn: '指定行数' } },
      { name: 'follow', short: 'f', desc: { en: 'Follow appended data', zh_cn: '持续跟踪新内容' } },
    ],
  },
  {
    name: 'find',
    desc: { en: 'Search for files in a directory tree', zh_cn: '在目录树中查找文件' },
    flags: [
      { name: 'name', value: true, desc: { en: 'Match file name pattern', zh_cn: '按文件名匹配' } },
      { name: 'type', value: true, desc: { en: 'f=file d=dir l=link', zh_cn: '按类型匹配（f文件/d目录）' } },
      { name: 'size', value: true, desc: { en: 'Match file size', zh_cn: '按大小匹配' } },
      { name: 'mtime', value: true, desc: { en: 'Match modification days', zh_cn: '按修改天数匹配' } },
      { name: 'exec', value: true, desc: { en: 'Run a command per match', zh_cn: '对结果执行命令' } },
      { name: 'delete', desc: { en: 'Delete matched files', zh_cn: '删除匹配的文件' } },
    ],
  },
  {
    name: 'grep',
    desc: { en: 'Search text with patterns', zh_cn: '按模式搜索文本' },
    flags: [
      { name: 'ignore-case', short: 'i', desc: { en: 'Case-insensitive', zh_cn: '忽略大小写' } },
      { name: 'recursive', short: 'r', desc: { en: 'Search directories recursively', zh_cn: '递归搜索目录' } },
      { name: 'line-number', short: 'n', desc: { en: 'Show line numbers', zh_cn: '显示行号' } },
      { name: 'invert-match', short: 'v', desc: { en: 'Show non-matching lines', zh_cn: '显示不匹配的行' } },
      { name: 'extended-regexp', short: 'E', desc: { en: 'Extended regex', zh_cn: '使用扩展正则' } },
      { name: 'count', short: 'c', desc: { en: 'Count matching lines', zh_cn: '统计匹配行数' } },
      { name: 'files-with-matches', short: 'l', desc: { en: 'List matching file names', zh_cn: '只列出匹配的文件名' } },
      { name: 'after-context', short: 'A', value: true, desc: { en: 'Lines of context after', zh_cn: '显示后 N 行上下文' } },
      { name: 'before-context', short: 'B', value: true, desc: { en: 'Lines of context before', zh_cn: '显示前 N 行上下文' } },
    ],
  },
  {
    name: 'sed',
    desc: { en: 'Stream editor for text substitution', zh_cn: '流编辑器，文本替换' },
    flags: [
      { name: 'in-place', short: 'i', desc: { en: 'Edit files in place', zh_cn: '原地修改文件' } },
      { name: 'expression', short: 'e', value: true, desc: { en: 'Add a script', zh_cn: '指定脚本表达式' } },
      { name: 'quiet', short: 'n', desc: { en: 'Suppress automatic output', zh_cn: '关闭自动输出' } },
      { name: 'regexp-extended', short: 'E', desc: { en: 'Extended regex', zh_cn: '使用扩展正则' } },
    ],
  },
  {
    name: 'awk',
    desc: { en: 'Pattern scanning and text processing', zh_cn: '模式扫描与文本处理' },
    flags: [
      { name: 'field-separator', short: 'F', value: true, desc: { en: 'Set field separator', zh_cn: '指定字段分隔符' } },
      { name: 'assign', short: 'v', value: true, desc: { en: 'Assign a variable', zh_cn: '赋值变量' } },
    ],
  },
  {
    name: 'sort',
    desc: { en: 'Sort lines of text', zh_cn: '对文本行排序' },
    flags: [
      { name: 'numeric-sort', short: 'n', desc: { en: 'Numeric order', zh_cn: '按数字排序' } },
      { name: 'reverse', short: 'r', desc: { en: 'Reverse order', zh_cn: '逆序' } },
      { name: 'unique', short: 'u', desc: { en: 'Drop duplicates', zh_cn: '去重' } },
      { name: 'key', short: 'k', value: true, desc: { en: 'Sort by a field', zh_cn: '按字段排序' } },
    ],
  },
  { name: 'uniq', desc: { en: 'Filter repeated lines', zh_cn: '过滤重复行' }, flags: [{ name: 'count', short: 'c', desc: { en: 'Prefix count', zh_cn: '显示重复次数' } }] },
  { name: 'wc', desc: { en: 'Count lines, words, bytes', zh_cn: '统计行数、单词数' }, flags: [{ name: 'lines', short: 'l' }, { name: 'words', short: 'w' }, { name: 'bytes', short: 'c' }] },
  { name: 'cut', desc: { en: 'Extract fields from lines', zh_cn: '截取字段' }, flags: [{ name: 'delimiter', short: 'd', value: true, desc: { en: 'Field delimiter', zh_cn: '字段分隔符' } }, { name: 'fields', short: 'f', value: true, desc: { en: 'Field selection', zh_cn: '选择字段' } }] },
  {
    name: 'tar',
    desc: { en: 'Archive and extract files', zh_cn: '打包与解包文件' },
    flags: [
      { name: 'create', short: 'c', desc: { en: 'Create an archive', zh_cn: '创建归档' } },
      { name: 'extract', short: 'x', desc: { en: 'Extract an archive', zh_cn: '解包归档' } },
      { name: 'gzip', short: 'z', desc: { en: 'Filter through gzip', zh_cn: 'gzip 压缩' } },
      { name: 'verbose', short: 'v', desc: { en: 'List files processed', zh_cn: '显示处理过程' } },
      { name: 'file', short: 'f', value: true, desc: { en: 'Archive file name', zh_cn: '指定归档文件' } },
      { name: 'directory', short: 'C', value: true, desc: { en: 'Change directory first', zh_cn: '先切换目录' } },
    ],
  },
  { name: 'gzip', desc: { en: 'Compress files', zh_cn: '压缩文件' }, flags: [{ name: 'decompress', short: 'd' }, { name: 'keep', short: 'k' }, { name: 'recursive', short: 'r' }] },
  { name: 'zip', desc: { en: 'Create zip archives', zh_cn: '创建 zip 压缩包' }, flags: [{ name: 'recursive', short: 'r', desc: { en: 'Include directories', zh_cn: '包含目录' } }] },
  { name: 'unzip', desc: { en: 'Extract zip archives', zh_cn: '解压 zip 压缩包' }, flags: [{ name: 'directory', short: 'd', value: true, desc: { en: 'Extract into a directory', zh_cn: '解压到指定目录' } }] },
  {
    name: 'du',
    desc: { en: 'Estimate disk usage', zh_cn: '统计磁盘占用' },
    flags: [
      { name: 'human-readable', short: 'h', desc: { en: 'Human-readable sizes', zh_cn: '可读大小' } },
      { name: 'summarize', short: 's', desc: { en: 'Total only', zh_cn: '只显示总计' } },
      { name: 'max-depth', short: 'd', value: true, desc: { en: 'Limit depth', zh_cn: '限制层级' } },
    ],
  },
  {
    name: 'df',
    desc: { en: 'Report filesystem usage', zh_cn: '查看文件系统用量' },
    flags: [
      { name: 'human-readable', short: 'h', desc: { en: 'Human-readable sizes', zh_cn: '可读大小' } },
      { name: 'print-type', short: 'T', desc: { en: 'Show filesystem type', zh_cn: '显示文件系统类型' } },
      { name: 'inodes', short: 'i', desc: { en: 'Show inode usage', zh_cn: '显示 inode 用量' } },
    ],
  },

  // ── Processes & system ──
  { name: 'ps', desc: { en: 'Report running processes', zh_cn: '查看进程状态' }, flags: [{ name: 'all', short: 'a' }, { name: 'user', short: 'u' }, { name: 'select', short: 'x' }, { name: 'every', short: 'e', desc: { en: 'All processes', zh_cn: '所有进程' } }, { name: 'full', short: 'f', desc: { en: 'Full-format listing', zh_cn: '完整格式' } }] },
  { name: 'top', desc: { en: 'Live process monitor', zh_cn: '实时进程监控' }, flags: [{ name: 'pid', short: 'p', value: true, desc: { en: 'Monitor specific PIDs', zh_cn: '监控指定进程' } }, { name: 'delay', short: 'd', value: true, desc: { en: 'Refresh interval', zh_cn: '刷新间隔' } }] },
  { name: 'kill', desc: { en: 'Send a signal to a process', zh_cn: '向进程发送信号' }, flags: [{ name: 'signal', short: 's', value: true, desc: { en: 'Signal to send', zh_cn: '指定信号' } }, { name: 'sigkill', short: '9', desc: { en: 'Force kill', zh_cn: '强制终止' } }, { name: 'list', short: 'l', desc: { en: 'List signal names', zh_cn: '列出信号名' } }] },
  { name: 'killall', desc: { en: 'Kill processes by name', zh_cn: '按名称终止进程' }, flags: [{ name: 'interactive', short: 'i' }] },
  { name: 'which', desc: { en: 'Locate a command in PATH', zh_cn: '查找命令位置' } },
  { name: 'whereis', desc: { en: 'Locate a command\'s binary and manual', zh_cn: '查找命令与手册位置' } },
  { name: 'whoami', desc: { en: 'Print the current user', zh_cn: '显示当前用户' } },
  { name: 'uname', desc: { en: 'Print system information', zh_cn: '显示系统信息' }, flags: [{ name: 'all', short: 'a', desc: { en: 'All information', zh_cn: '全部信息' } }, { name: 'kernel-release', short: 'r' }] },
  { name: 'uptime', desc: { en: 'Show how long the system has run', zh_cn: '查看系统运行时长' } },
  { name: 'free', desc: { en: 'Show memory usage', zh_cn: '查看内存用量' }, flags: [{ name: 'human', short: 'h', desc: { en: 'Human-readable sizes', zh_cn: '可读大小' } }, { name: 'mebi', short: 'm' }, { name: 'giga', short: 'g' }] },
  { name: 'lsof', desc: { en: 'List open files', zh_cn: '查看打开的文件' }, flags: [{ name: 'internet', short: 'i', value: true, desc: { en: 'Internet address match', zh_cn: '按网络地址过滤' } }, { name: 'process', short: 'p', value: true }] },
  { name: 'date', desc: { en: 'Print or set the date', zh_cn: '显示或设置日期' }, flags: [{ name: 'date', short: 'd', value: true, desc: { en: 'Display a given date', zh_cn: '显示指定日期' } }] },
  { name: 'watch', desc: { en: 'Run a command repeatedly', zh_cn: '周期性执行命令' }, flags: [{ name: 'interval', short: 'n', value: true, desc: { en: 'Interval in seconds', zh_cn: '间隔秒数' } }, { name: 'differences', short: 'd', desc: { en: 'Highlight changes', zh_cn: '高亮变化' } }] },

  {
    name: 'systemctl',
    desc: { en: 'Control systemd services', zh_cn: '管理 systemd 服务' },
    subs: [
      { name: 'status', desc: { en: 'Show service status', zh_cn: '查看服务状态' } },
      { name: 'start', desc: { en: 'Start a service', zh_cn: '启动服务' } },
      { name: 'stop', desc: { en: 'Stop a service', zh_cn: '停止服务' } },
      { name: 'restart', desc: { en: 'Restart a service', zh_cn: '重启服务' } },
      { name: 'reload', desc: { en: 'Reload a service', zh_cn: '重载服务' } },
      { name: 'enable', desc: { en: 'Enable at boot', zh_cn: '设置开机自启' } },
      { name: 'disable', desc: { en: 'Disable at boot', zh_cn: '取消开机自启' } },
      { name: 'mask', desc: { en: 'Prevent a service from starting', zh_cn: '禁止服务启动' } },
      { name: 'unmask', desc: { en: 'Unmask a service', zh_cn: '解除服务禁止' } },
      { name: 'list-units', desc: { en: 'List loaded units', zh_cn: '列出已加载单元' } },
      { name: 'list-unit-files', desc: { en: 'List installed unit files', zh_cn: '列出已安装单元' } },
      { name: 'daemon-reload', desc: { en: 'Reload systemd configuration', zh_cn: '重载 systemd 配置' } },
      { name: 'is-active', desc: { en: 'Check if a service is active', zh_cn: '检查服务是否活跃' } },
      { name: 'cat', desc: { en: 'Show a unit file', zh_cn: '查看单元文件' } },
    ],
    flags: [{ name: 'now', desc: { en: 'Enable and start (or disable and stop) now', zh_cn: '立即启停' } }, { name: 'type', short: 't', value: true }, { name: 'all', short: 'a' }],
  },
  {
    name: 'journalctl',
    desc: { en: 'Query the systemd journal', zh_cn: '查询 systemd 日志' },
    flags: [
      { name: 'follow', short: 'f', desc: { en: 'Follow new entries', zh_cn: '持续跟踪日志' } },
      { name: 'unit', short: 'u', value: true, desc: { en: 'Filter by unit', zh_cn: '按服务单元过滤' } },
      { name: 'lines', short: 'n', value: true, desc: { en: 'Number of entries', zh_cn: '指定条数' } },
      { name: 'since', value: true, desc: { en: 'Start from a time', zh_cn: '起始时间' } },
      { name: 'boot', short: 'b', desc: { en: 'Current boot only', zh_cn: '仅本次开机' } },
    ],
  },
  { name: 'crontab', desc: { en: 'Manage scheduled tasks', zh_cn: '管理定时任务' }, flags: [{ name: 'edit', short: 'e', desc: { en: 'Edit the crontab', zh_cn: '编辑定时任务' } }, { name: 'list', short: 'l', desc: { en: 'List the crontab', zh_cn: '列出定时任务' } }, { name: 'remove', short: 'r', desc: { en: 'Remove the crontab', zh_cn: '删除定时任务' } }] },
  { name: 'useradd', desc: { en: 'Create a user account', zh_cn: '创建用户' }, flags: [{ name: 'create-home', short: 'm' }, { name: 'shell', short: 's', value: true }] },
  { name: 'userdel', desc: { en: 'Delete a user account', zh_cn: '删除用户' }, flags: [{ name: 'remove', short: 'r', desc: { en: 'Remove home directory', zh_cn: '同时删除主目录' } }] },
  { name: 'usermod', desc: { en: 'Modify a user account', zh_cn: '修改用户' }, flags: [{ name: 'append', short: 'a' }, { name: 'groups', short: 'G', value: true }, { name: 'shell', short: 's', value: true }] },
  { name: 'passwd', desc: { en: 'Change a user password', zh_cn: '修改用户密码' } },
  { name: 'su', desc: { en: 'Switch user', zh_cn: '切换用户' }, flags: [{ name: 'login', short: 'l' }, { name: 'command', short: 'c', value: true }] },
  { name: 'mount', desc: { en: 'Mount a filesystem', zh_cn: '挂载文件系统' } },
  { name: 'umount', desc: { en: 'Unmount a filesystem', zh_cn: '卸载文件系统' } },
  { name: 'lsblk', desc: { en: 'List block devices', zh_cn: '列出块设备' }, flags: [{ name: 'fs', short: 'f', desc: { en: 'Show filesystems', zh_cn: '显示文件系统' } }] },

  // ── Network ──
  {
    name: 'ssh',
    desc: { en: 'Open an SSH connection', zh_cn: '建立 SSH 连接' },
    flags: [
      { name: 'port', short: 'p', value: true, desc: { en: 'Remote port', zh_cn: '指定端口' } },
      { name: 'identity', short: 'i', value: true, desc: { en: 'Private key file', zh_cn: '指定私钥' } },
      { name: 'local-forward', short: 'L', value: true, desc: { en: 'Local port forwarding', zh_cn: '本地端口转发' } },
      { name: 'remote-forward', short: 'R', value: true, desc: { en: 'Remote port forwarding', zh_cn: '远程端口转发' } },
      { name: 'dynamic-forward', short: 'D', value: true, desc: { en: 'SOCKS proxy', zh_cn: '动态转发（SOCKS）' } },
      { name: 'no-exec', short: 'N', desc: { en: 'No remote command, forwarding only', zh_cn: '不执行远程命令，仅转发' } },
      { name: 'verbose', short: 'v', desc: { en: 'Verbose output', zh_cn: '详细输出' } },
    ],
  },
  { name: 'scp', desc: { en: 'Copy files over SSH', zh_cn: '通过 SSH 复制文件' }, flags: [{ name: 'recursive', short: 'r' }, { name: 'port', short: 'P', value: true }] },
  {
    name: 'rsync',
    desc: { en: 'Synchronize files efficiently', zh_cn: '高效同步文件' },
    flags: [
      { name: 'archive', short: 'a', desc: { en: 'Archive mode', zh_cn: '归档模式' } },
      { name: 'verbose', short: 'v' },
      { name: 'compress', short: 'z' },
      { name: 'recursive', short: 'r' },
      { name: 'delete', desc: { en: 'Delete extraneous files', zh_cn: '删除多余文件' } },
      { name: 'partial-progress', short: 'P' },
      { name: 'rsh', short: 'e', value: true },
    ],
  },
  { name: 'ping', desc: { en: 'Send ICMP echo requests', zh_cn: '测试网络连通性' }, flags: [{ name: 'count', short: 'c', value: true, desc: { en: 'Number of packets', zh_cn: '指定次数' } }, { name: 'interval', short: 'i', value: true }, { name: 'timeout', short: 'W', value: true }] },
  {
    name: 'curl',
    desc: { en: 'Transfer data from or to a URL', zh_cn: 'URL 数据传输工具' },
    flags: [
      { name: 'request', short: 'X', value: true, desc: { en: 'HTTP method', zh_cn: 'HTTP 方法' } },
      { name: 'header', short: 'H', value: true, desc: { en: 'Add a header', zh_cn: '添加请求头' } },
      { name: 'data', short: 'd', value: true, desc: { en: 'Request body', zh_cn: '请求体' } },
      { name: 'form', short: 'F', value: true, desc: { en: 'Multipart form', zh_cn: '表单上传' } },
      { name: 'output', short: 'o', value: true, desc: { en: 'Write to a file', zh_cn: '输出到文件' } },
      { name: 'location', short: 'L', desc: { en: 'Follow redirects', zh_cn: '跟随重定向' } },
      { name: 'head', short: 'I', desc: { en: 'Fetch headers only', zh_cn: '只取响应头' } },
      { name: 'silent', short: 's', desc: { en: 'Silent mode', zh_cn: '静默模式' } },
      { name: 'insecure', short: 'k', desc: { en: 'Skip TLS verification', zh_cn: '跳过 TLS 校验' } },
      { name: 'user', short: 'u', value: true, desc: { en: 'Basic auth user:password', zh_cn: 'Basic 认证' } },
    ],
  },
  { name: 'wget', desc: { en: 'Download files from the web', zh_cn: '下载网络文件' }, flags: [{ name: 'output-document', short: 'O', value: true, desc: { en: 'Save as a given name', zh_cn: '指定保存文件名' } }, { name: 'continue', short: 'c', desc: { en: 'Resume download', zh_cn: '断点续传' } }, { name: 'quiet', short: 'q' }, { name: 'directory-prefix', short: 'P', value: true }] },
  { name: 'netstat', desc: { en: 'Show network connections', zh_cn: '查看网络连接' }, flags: [{ name: 'tcp', short: 't' }, { name: 'udp', short: 'u' }, { name: 'listening', short: 'l' }, { name: 'numeric', short: 'n' }, { name: 'all', short: 'a' }, { name: 'program', short: 'p' }] },
  { name: 'ss', desc: { en: 'Inspect sockets', zh_cn: '查看套接字连接' }, flags: [{ name: 'tcp', short: 't' }, { name: 'udp', short: 'u' }, { name: 'listening', short: 'l' }, { name: 'numeric', short: 'n' }, { name: 'all', short: 'a' }, { name: 'processes', short: 'p' }, { name: 'summary', short: 's' }] },
  {
    name: 'ip',
    desc: { en: 'Show or manage network interfaces and routes', zh_cn: '查看或管理网络与路由' },
    subs: [
      { name: 'addr', desc: { en: 'Interface addresses', zh_cn: '接口地址' }, subs: [{ name: 'show' }, { name: 'add' }, { name: 'del' }, { name: 'flush' }] },
      { name: 'link', desc: { en: 'Interface configuration', zh_cn: '接口配置' }, subs: [{ name: 'show' }, { name: 'set' }] },
      { name: 'route', desc: { en: 'Routing table', zh_cn: '路由表' }, subs: [{ name: 'show' }, { name: 'add' }, { name: 'del' }, { name: 'get' }] },
      { name: 'neigh', desc: { en: 'ARP neighbor table', zh_cn: 'ARP 邻居表' }, subs: [{ name: 'show' }, { name: 'add' }, { name: 'del' }, { name: 'flush' }] },
    ],
  },
  { name: 'dig', desc: { en: 'Query DNS servers', zh_cn: 'DNS 查询' }, flags: [{ name: 'short', desc: { en: 'Answer section only', zh_cn: '只显示应答' } }, { name: 'reverse', short: 'x' }] },
  { name: 'nslookup', desc: { en: 'Query DNS servers', zh_cn: 'DNS 查询' } },
  { name: 'traceroute', desc: { en: 'Trace the route to a host', zh_cn: '追踪路由' }, flags: [{ name: 'max-hops', short: 'm', value: true }] },
  { name: 'nc', desc: { en: 'Arbitrary TCP/UDP connections', zh_cn: 'TCP/UDP 连接工具' }, flags: [{ name: 'listen', short: 'l', desc: { en: 'Listen for connections', zh_cn: '监听端口' } }, { name: 'port', short: 'p', value: true }, { name: 'udp', short: 'u' }] },
  { name: 'tee', desc: { en: 'Write to files and stdout', zh_cn: '分流输出到文件' }, flags: [{ name: 'append', short: 'a', desc: { en: 'Append instead of overwrite', zh_cn: '追加而非覆盖' } }] },
  {
    name: 'xargs',
    desc: { en: 'Build command lines from input', zh_cn: '将输入转为命令参数' },
    flags: [
      { name: 'replace', short: 'I', value: true, desc: { en: 'Placeholder for input', zh_cn: '输入占位符' } },
      { name: 'max-args', short: 'n', value: true, desc: { en: 'Arguments per invocation', zh_cn: '每次参数个数' } },
      { name: 'max-procs', short: 'P', value: true, desc: { en: 'Parallel processes', zh_cn: '并行进程数' } },
      { name: 'null', short: '0', desc: { en: 'NUL-separated input', zh_cn: '以 NUL 分隔输入' } },
      { name: 'no-run-if-empty', short: 'r' },
    ],
  },
  {
    name: 'jq',
    desc: { en: 'Process JSON', zh_cn: '处理 JSON' },
    flags: [
      { name: 'raw-output', short: 'r', desc: { en: 'Output raw strings', zh_cn: '输出原始字符串' } },
      { name: 'compact-output', short: 'c', desc: { en: 'Compact output', zh_cn: '紧凑输出' } },
      { name: 'exit-status', short: 'e' },
      { name: 'slurp', short: 's' },
    ],
  },

  // ── Dev tools ──
  {
    name: 'git',
    desc: { en: 'Distributed version control', zh_cn: '分布式版本控制' },
    subs: [
      { name: 'init', desc: { en: 'Create an empty repository', zh_cn: '初始化仓库' } },
      { name: 'clone', desc: { en: 'Clone a repository', zh_cn: '克隆仓库' }, flags: [{ name: 'depth', value: true, desc: { en: 'Shallow clone depth', zh_cn: '浅克隆深度' } }, { name: 'branch', short: 'b', value: true }] },
      { name: 'status', desc: { en: 'Show the working tree status', zh_cn: '查看工作区状态' }, flags: [{ name: 'short', short: 's' }] },
      { name: 'add', desc: { en: 'Stage changes', zh_cn: '暂存修改' }, flags: [{ name: 'all', short: 'A' }, { name: 'patch', short: 'p' }, { name: 'force', short: 'f' }] },
      { name: 'commit', desc: { en: 'Record staged changes', zh_cn: '提交修改' }, flags: [{ name: 'message', short: 'm', value: true, desc: { en: 'Commit message', zh_cn: '提交说明' } }, { name: 'all', short: 'a', desc: { en: 'Stage tracked changes first', zh_cn: '自动暂存已跟踪文件' } }, { name: 'amend', desc: { en: 'Amend the last commit', zh_cn: '修补上次提交' } }] },
      { name: 'push', desc: { en: 'Update remote refs', zh_cn: '推送到远程' }, flags: [{ name: 'force', desc: { en: 'Force update', zh_cn: '强制推送' } }, { name: 'set-upstream', short: 'u' }, { name: 'all' }] },
      { name: 'pull', desc: { en: 'Fetch and integrate changes', zh_cn: '拉取并合并' }, flags: [{ name: 'rebase', short: 'r', desc: { en: 'Rebase local commits', zh_cn: '以 rebase 方式合并' } }] },
      { name: 'fetch', desc: { en: 'Download objects and refs', zh_cn: '拉取远程对象' }, flags: [{ name: 'all', short: 'a' }, { name: 'prune', short: 'p' }] },
      { name: 'branch', desc: { en: 'List or manage branches', zh_cn: '分支管理' }, flags: [{ name: 'delete', short: 'd' }, { name: 'delete-force', short: 'D' }, { name: 'all', short: 'a' }, { name: 'move', short: 'm' }] },
      { name: 'checkout', desc: { en: 'Switch branches or restore files', zh_cn: '切换分支或恢复文件' }, flags: [{ name: 'branch', short: 'b', desc: { en: 'Create and switch', zh_cn: '新建并切换分支' } }] },
      { name: 'switch', desc: { en: 'Switch branches', zh_cn: '切换分支' }, flags: [{ name: 'create', short: 'c' }] },
      { name: 'merge', desc: { en: 'Join two histories', zh_cn: '合并分支' }, flags: [{ name: 'abort' }, { name: 'no-ff' }, { name: 'squash' }] },
      { name: 'rebase', desc: { en: 'Replay commits on a new base', zh_cn: '变基' }, flags: [{ name: 'continue' }, { name: 'abort' }, { name: 'interactive', short: 'i' }] },
      { name: 'stash', desc: { en: 'Stash local changes', zh_cn: '暂存工作区改动' }, subs: [{ name: 'list' }, { name: 'pop' }, { name: 'apply' }, { name: 'drop' }, { name: 'push' }] },
      { name: 'log', desc: { en: 'Show commit history', zh_cn: '查看提交历史' }, flags: [{ name: 'oneline' }, { name: 'graph' }, { name: 'all', short: 'a' }, { name: 'patch', short: 'p' }, { name: 'number', short: 'n', value: true }] },
      { name: 'diff', desc: { en: 'Show changes', zh_cn: '查看差异' }, flags: [{ name: 'staged', desc: { en: 'Staged vs HEAD', zh_cn: '暂存区与 HEAD 对比' } }, { name: 'stat' }] },
      { name: 'show', desc: { en: 'Show an object\'s details', zh_cn: '查看提交/对象详情' } },
      { name: 'tag', desc: { en: 'Create or list tags', zh_cn: '标签管理' }, flags: [{ name: 'delete', short: 'd' }, { name: 'list', short: 'l' }] },
      { name: 'remote', desc: { en: 'Manage remotes', zh_cn: '远程仓库管理' }, subs: [{ name: 'add' }, { name: 'remove' }, { name: 'set-url' }, { name: 'prune' }], flags: [{ name: 'verbose', short: 'v' }] },
      { name: 'reset', desc: { en: 'Reset the HEAD to a commit', zh_cn: '重置 HEAD' }, flags: [{ name: 'soft' }, { name: 'mixed' }, { name: 'hard', desc: { en: 'Discard all changes', zh_cn: '丢弃全部改动' } }] },
      { name: 'revert', desc: { en: 'Revert commits', zh_cn: '回滚提交' }, flags: [{ name: 'no-commit', short: 'n' }] },
      { name: 'cherry-pick', desc: { en: 'Apply commits from another branch', zh_cn: '摘取提交' }, flags: [{ name: 'no-commit', short: 'n' }] },
      { name: 'blame', desc: { en: 'Show who last changed each line', zh_cn: '逐行追溯修改人' } },
      { name: 'clean', desc: { en: 'Remove untracked files', zh_cn: '清理未跟踪文件' }, flags: [{ name: 'force', short: 'f' }, { name: 'directories', short: 'd' }, { name: 'dry-run', short: 'n' }] },
      { name: 'config', desc: { en: 'Get and set repository options', zh_cn: '读写仓库配置' }, flags: [{ name: 'global' }, { name: 'local' }] },
    ],
    flags: [{ name: 'version' }, { name: 'git-dir', short: 'C', value: true }],
  },
  {
    name: 'docker',
    desc: { en: 'Manage containers and images', zh_cn: '容器与镜像管理' },
    subs: [
      { name: 'ps', desc: { en: 'List containers', zh_cn: '列出容器' }, flags: [{ name: 'all', short: 'a' }, { name: 'quiet', short: 'q' }, { name: 'size', short: 's' }] },
      { name: 'images', desc: { en: 'List images', zh_cn: '列出镜像' }, flags: [{ name: 'all', short: 'a' }, { name: 'quiet', short: 'q' }] },
      {
        name: 'run',
        desc: { en: 'Create and start a container', zh_cn: '运行容器' },
        flags: [
          { name: 'detach', short: 'd', desc: { en: 'Run in background', zh_cn: '后台运行' } },
          { name: 'interactive', short: 'i', desc: { en: 'Keep stdin open', zh_cn: '保持标准输入' } },
          { name: 'tty', short: 't', desc: { en: 'Allocate a pseudo-TTY', zh_cn: '分配伪终端' } },
          { name: 'name', value: true, desc: { en: 'Container name', zh_cn: '容器名' } },
          { name: 'publish', short: 'p', value: true, desc: { en: 'Publish a port', zh_cn: '映射端口' } },
          { name: 'volume', short: 'v', value: true, desc: { en: 'Mount a volume', zh_cn: '挂载数据卷' } },
          { name: 'env', short: 'e', value: true, desc: { en: 'Set an environment variable', zh_cn: '设置环境变量' } },
          { name: 'rm', desc: { en: 'Remove on exit', zh_cn: '退出后自动删除' } },
          { name: 'restart', value: true, desc: { en: 'Restart policy', zh_cn: '重启策略' } },
        ],
      },
      { name: 'exec', desc: { en: 'Run a command in a container', zh_cn: '在容器内执行命令' }, flags: [{ name: 'interactive', short: 'i' }, { name: 'tty', short: 't' }, { name: 'env', short: 'e', value: true }, { name: 'workdir', short: 'w', value: true }] },
      { name: 'stop', desc: { en: 'Stop containers', zh_cn: '停止容器' }, flags: [{ name: 'time', short: 't', value: true }] },
      { name: 'start', desc: { en: 'Start containers', zh_cn: '启动容器' } },
      { name: 'restart', desc: { en: 'Restart containers', zh_cn: '重启容器' } },
      { name: 'rm', desc: { en: 'Remove containers', zh_cn: '删除容器' }, flags: [{ name: 'force', short: 'f' }, { name: 'volumes', short: 'v' }] },
      { name: 'rmi', desc: { en: 'Remove images', zh_cn: '删除镜像' }, flags: [{ name: 'force', short: 'f' }] },
      { name: 'build', desc: { en: 'Build an image', zh_cn: '构建镜像' }, flags: [{ name: 'tag', short: 't', value: true, desc: { en: 'Name and tag', zh_cn: '命名并打标签' } }, { name: 'file', short: 'f', value: true }, { name: 'no-cache' }, { name: 'pull' }] },
      { name: 'pull', desc: { en: 'Download an image', zh_cn: '拉取镜像' }, flags: [{ name: 'all-tags', short: 'a' }] },
      { name: 'push', desc: { en: 'Upload an image', zh_cn: '推送镜像' } },
      { name: 'logs', desc: { en: 'Show container logs', zh_cn: '查看容器日志' }, flags: [{ name: 'follow', short: 'f', desc: { en: 'Follow output', zh_cn: '持续跟踪' } }, { name: 'tail', value: true }, { name: 'timestamps', short: 't' }, { name: 'since', value: true }] },
      { name: 'inspect', desc: { en: 'Show object details', zh_cn: '查看详细信息' } },
      { name: 'stats', desc: { en: 'Live resource usage', zh_cn: '实时资源占用' }, flags: [{ name: 'all', short: 'a' }, { name: 'no-stream' }] },
      { name: 'cp', desc: { en: 'Copy files with containers', zh_cn: '与容器互拷文件' }, flags: [{ name: 'archive', short: 'a' }] },
      { name: 'tag', desc: { en: 'Tag an image', zh_cn: '镜像打标签' } },
      { name: 'commit', desc: { en: 'Commit a container to an image', zh_cn: '容器固化为镜像' } },
      { name: 'network', desc: { en: 'Manage networks', zh_cn: '网络管理' }, subs: [{ name: 'ls' }, { name: 'create' }, { name: 'rm' }, { name: 'inspect' }, { name: 'connect' }, { name: 'disconnect' }] },
      { name: 'volume', desc: { en: 'Manage volumes', zh_cn: '数据卷管理' }, subs: [{ name: 'ls' }, { name: 'create' }, { name: 'rm' }, { name: 'inspect' }, { name: 'prune' }] },
      {
        name: 'compose',
        desc: { en: 'Manage multi-container applications', zh_cn: '编排多容器应用' },
        subs: [
          { name: 'up', desc: { en: 'Create and start services', zh_cn: '创建并启动服务' }, flags: [{ name: 'detach', short: 'd' }, { name: 'build' }, { name: 'force-recreate' }] },
          { name: 'down', desc: { en: 'Stop and remove services', zh_cn: '停止并移除服务' }, flags: [{ name: 'volumes', short: 'v' }] },
          { name: 'ps', flags: [{ name: 'all', short: 'a' }] },
          { name: 'logs', flags: [{ name: 'follow', short: 'f' }, { name: 'tail', value: true }] },
          { name: 'build' },
          { name: 'restart' },
          { name: 'exec' },
          { name: 'config' },
          { name: 'pull' },
        ],
      },
      { name: 'system', desc: { en: 'Manage docker engine', zh_cn: '引擎管理' }, subs: [{ name: 'info' }, { name: 'df' }, { name: 'prune' }] },
      { name: 'login', desc: { en: 'Log in to a registry', zh_cn: '登录镜像仓库' } },
      { name: 'logout', desc: { en: 'Log out of a registry', zh_cn: '退出镜像仓库' } },
    ],
  },
  {
    name: 'nerdctl',
    desc: { en: 'Docker-compatible CLI for containerd', zh_cn: 'containerd 的 Docker 兼容命令行' },
    subs: [
      { name: 'ps', desc: { en: 'List containers', zh_cn: '列出容器' }, flags: [{ name: 'all', short: 'a' }, { name: 'quiet', short: 'q' }] },
      { name: 'images', desc: { en: 'List images', zh_cn: '列出镜像' }, flags: [{ name: 'all', short: 'a' }, { name: 'quiet', short: 'q' }] },
      {
        name: 'run',
        desc: { en: 'Create and start a container', zh_cn: '运行容器' },
        flags: [
          { name: 'detach', short: 'd', desc: { en: 'Run in background', zh_cn: '后台运行' } },
          { name: 'interactive', short: 'i' },
          { name: 'tty', short: 't' },
          { name: 'name', value: true },
          { name: 'publish', short: 'p', value: true, desc: { en: 'Publish a port', zh_cn: '映射端口' } },
          { name: 'volume', short: 'v', value: true, desc: { en: 'Mount a volume', zh_cn: '挂载数据卷' } },
          { name: 'env', short: 'e', value: true },
          { name: 'rm', desc: { en: 'Remove on exit', zh_cn: '退出后自动删除' } },
          { name: 'restart', value: true },
        ],
      },
      { name: 'exec', desc: { en: 'Run a command in a container', zh_cn: '在容器内执行命令' }, flags: [{ name: 'interactive', short: 'i' }, { name: 'tty', short: 't' }] },
      { name: 'stop', desc: { en: 'Stop containers', zh_cn: '停止容器' } },
      { name: 'start', desc: { en: 'Start containers', zh_cn: '启动容器' } },
      { name: 'restart', desc: { en: 'Restart containers', zh_cn: '重启容器' } },
      { name: 'rm', desc: { en: 'Remove containers', zh_cn: '删除容器' }, flags: [{ name: 'force', short: 'f' }] },
      { name: 'rmi', desc: { en: 'Remove images', zh_cn: '删除镜像' }, flags: [{ name: 'force', short: 'f' }] },
      { name: 'build', desc: { en: 'Build an image', zh_cn: '构建镜像' }, flags: [{ name: 'tag', short: 't', value: true }, { name: 'file', short: 'f', value: true }, { name: 'no-cache' }] },
      { name: 'pull', desc: { en: 'Download an image', zh_cn: '拉取镜像' } },
      { name: 'push', desc: { en: 'Upload an image', zh_cn: '推送镜像' } },
      { name: 'logs', desc: { en: 'Show container logs', zh_cn: '查看容器日志' }, flags: [{ name: 'follow', short: 'f' }, { name: 'tail', value: true }, { name: 'timestamps', short: 't' }] },
      { name: 'inspect', desc: { en: 'Show object details', zh_cn: '查看详细信息' } },
      { name: 'stats', desc: { en: 'Live resource usage', zh_cn: '实时资源占用' } },
      { name: 'cp', desc: { en: 'Copy files with containers', zh_cn: '与容器互拷文件' } },
      { name: 'tag', desc: { en: 'Tag an image', zh_cn: '镜像打标签' } },
      { name: 'commit', desc: { en: 'Commit a container to an image', zh_cn: '容器固化为镜像' } },
      {
        name: 'compose',
        desc: { en: 'Manage multi-container applications', zh_cn: '编排多容器应用' },
        subs: [
          { name: 'up', flags: [{ name: 'detach', short: 'd' }, { name: 'build' }] },
          { name: 'down', flags: [{ name: 'volumes', short: 'v' }] },
          { name: 'ps' },
          { name: 'logs', flags: [{ name: 'follow', short: 'f' }] },
          { name: 'build' },
        ],
      },
      { name: 'network', desc: { en: 'Manage networks', zh_cn: '网络管理' }, subs: [{ name: 'ls' }, { name: 'create' }, { name: 'rm' }, { name: 'inspect' }] },
      { name: 'volume', desc: { en: 'Manage volumes', zh_cn: '数据卷管理' }, subs: [{ name: 'ls' }, { name: 'create' }, { name: 'rm' }, { name: 'inspect' }] },
      { name: 'login', desc: { en: 'Log in to a registry', zh_cn: '登录镜像仓库' } },
      { name: 'logout', desc: { en: 'Log out of a registry', zh_cn: '退出镜像仓库' } },
    ],
  },
  {
    name: 'ctr',
    desc: { en: 'containerd low-level CLI', zh_cn: 'containerd 底层客户端' },
    subs: [
      { name: 'run', desc: { en: 'Run a container', zh_cn: '运行容器' }, flags: [{ name: 'runtime', value: true }, { name: 'memory-limit', short: 'm', value: true }] },
      {
        name: 'images',
        desc: { en: 'Manage images', zh_cn: '镜像管理' },
        subs: [
          { name: 'pull', desc: { en: 'Download an image', zh_cn: '拉取镜像' } },
          { name: 'push', desc: { en: 'Upload an image', zh_cn: '推送镜像' } },
          { name: 'ls', desc: { en: 'List images', zh_cn: '列出镜像' } },
          { name: 'tag', desc: { en: 'Tag an image', zh_cn: '镜像打标签' } },
          { name: 'rm', desc: { en: 'Remove images', zh_cn: '删除镜像' } },
          { name: 'export' },
          { name: 'import' },
        ],
      },
      { name: 'containers', desc: { en: 'Manage containers', zh_cn: '容器管理' }, subs: [{ name: 'create' }, { name: 'ls' }, { name: 'rm' }] },
      {
        name: 'tasks',
        desc: { en: 'Manage running processes', zh_cn: '运行中进程管理' },
        subs: [
          { name: 'start' },
          { name: 'ls' },
          { name: 'kill' },
          { name: 'exec', desc: { en: 'Run a command in a task', zh_cn: '在任务内执行命令' }, flags: [{ name: 'exec-id', value: true }, { name: 'tty', short: 't' }] },
          { name: 'attach' },
          { name: 'pause' },
          { name: 'resume' },
        ],
      },
      { name: 'namespaces', desc: { en: 'Manage namespaces', zh_cn: '命名空间管理' }, subs: [{ name: 'create' }, { name: 'ls' }, { name: 'remove' }] },
      { name: 'snapshots', desc: { en: 'Manage snapshots', zh_cn: '快照管理' }, subs: [{ name: 'ls' }, { name: 'commit' }, { name: 'prepare' }, { name: 'mount' }] },
      { name: 'plugins', desc: { en: 'List containerd plugins', zh_cn: '列出 containerd 插件' }, flags: [{ name: 'info', short: 'd' }] },
      { name: 'events', desc: { en: 'Stream containerd events', zh_cn: '监听 containerd 事件' } },
      { name: 'version', desc: { en: 'Show client and server versions', zh_cn: '查看客户端与服务端版本' } },
    ],
    flags: [{ name: 'namespace', short: 'n', value: true, desc: { en: 'Target namespace', zh_cn: '目标命名空间' } }, { name: 'address', short: 'a', value: true, desc: { en: 'containerd socket', zh_cn: 'containerd 套接字地址' } }, { name: 'debug' }],
  },
  {
    name: 'crictl',
    desc: { en: 'CRI-compatible CLI for Kubernetes runtimes', zh_cn: 'Kubernetes 运行时的 CRI 客户端' },
    subs: [
      { name: 'ps', desc: { en: 'List containers', zh_cn: '列出容器' }, flags: [{ name: 'all', short: 'a' }, { name: 'quiet', short: 'q' }] },
      { name: 'pods', desc: { en: 'List pods', zh_cn: '列出 Pod' }, flags: [{ name: 'name', value: true }] },
      { name: 'images', desc: { en: 'List images', zh_cn: '列出镜像' }, flags: [{ name: 'quiet', short: 'q' }] },
      { name: 'pull', desc: { en: 'Download an image', zh_cn: '拉取镜像' } },
      { name: 'exec', desc: { en: 'Run a command in a container', zh_cn: '在容器内执行命令' }, flags: [{ name: 'interactive', short: 'i' }, { name: 'tty', short: 't' }] },
      { name: 'logs', desc: { en: 'Show container logs', zh_cn: '查看容器日志' }, flags: [{ name: 'follow', short: 'f' }, { name: 'tail', value: true }] },
      { name: 'inspect', desc: { en: 'Inspect containers', zh_cn: '查看容器详情' } },
      { name: 'inspecti', desc: { en: 'Inspect images', zh_cn: '查看镜像详情' } },
      { name: 'inspectp', desc: { en: 'Inspect pods', zh_cn: '查看 Pod 详情' } },
      { name: 'rm', desc: { en: 'Remove containers', zh_cn: '删除容器' }, flags: [{ name: 'force', short: 'f' }] },
      { name: 'rmi', desc: { en: 'Remove images', zh_cn: '删除镜像' } },
      { name: 'rmp', desc: { en: 'Remove pods', zh_cn: '删除 Pod' }, flags: [{ name: 'force', short: 'f' }] },
      { name: 'stop', desc: { en: 'Stop containers', zh_cn: '停止容器' } },
      { name: 'stopp', desc: { en: 'Stop pods', zh_cn: '停止 Pod' } },
      { name: 'start', desc: { en: 'Start containers', zh_cn: '启动容器' } },
      { name: 'info', desc: { en: 'Show runtime info', zh_cn: '查看运行时信息' } },
      { name: 'version', desc: { en: 'Show client and runtime versions', zh_cn: '查看版本' } },
    ],
    flags: [{ name: 'runtime-endpoint', value: true, desc: { en: 'CRI runtime endpoint', zh_cn: 'CRI 运行时端点' } }, { name: 'image-endpoint', value: true }, { name: 'timeout', value: true }, { name: 'debug' }],
  },
  {
    name: 'kubectl',
    desc: { en: 'Control Kubernetes clusters', zh_cn: 'Kubernetes 集群管理' },
    subs: [
      { name: 'get', desc: { en: 'List resources', zh_cn: '查看资源' }, args: K8S_RESOURCES, flags: [{ name: 'output', short: 'o', value: true, desc: { en: 'Output format', zh_cn: '输出格式' } }, { name: 'watch', short: 'w' }, { name: 'all-namespaces', short: 'A' }, { name: 'namespace', short: 'n', value: true }] },
      { name: 'apply', desc: { en: 'Apply a configuration', zh_cn: '应用配置' }, flags: [{ name: 'filename', short: 'f', value: true, desc: { en: 'File or directory', zh_cn: '指定文件' } }, { name: 'namespace', short: 'n', value: true }, { name: 'kustomize', short: 'k', value: true }] },
      { name: 'delete', desc: { en: 'Delete resources', zh_cn: '删除资源' }, args: K8S_RESOURCES, flags: [{ name: 'filename', short: 'f', value: true }, { name: 'namespace', short: 'n', value: true }, { name: 'all' }] },
      { name: 'describe', desc: { en: 'Show resource details', zh_cn: '查看资源详情' }, args: K8S_RESOURCES, flags: [{ name: 'namespace', short: 'n', value: true }] },
      { name: 'logs', desc: { en: 'Show pod logs', zh_cn: '查看 Pod 日志' }, flags: [{ name: 'follow', short: 'f' }, { name: 'tail', value: true }, { name: 'previous', short: 'p' }, { name: 'namespace', short: 'n', value: true }] },
      { name: 'exec', desc: { en: 'Run a command in a container', zh_cn: '在容器内执行命令' }, flags: [{ name: 'stdin', short: 'i' }, { name: 'tty', short: 't' }, { name: 'namespace', short: 'n', value: true }] },
      { name: 'port-forward', desc: { en: 'Forward local ports to a pod', zh_cn: '端口转发' }, flags: [{ name: 'namespace', short: 'n', value: true }] },
      { name: 'scale', desc: { en: 'Resize a deployment', zh_cn: '调整副本数' }, flags: [{ name: 'replicas', value: true }] },
      { name: 'rollout', desc: { en: 'Manage rollouts', zh_cn: '发布管理' }, subs: [{ name: 'status' }, { name: 'restart' }, { name: 'undo' }, { name: 'history' }] },
      { name: 'edit', desc: { en: 'Edit a resource', zh_cn: '编辑资源' }, flags: [{ name: 'namespace', short: 'n', value: true }] },
      { name: 'cp', desc: { en: 'Copy files with pods', zh_cn: '与 Pod 互拷文件' }, flags: [{ name: 'namespace', short: 'n', value: true }] },
      { name: 'config', desc: { en: 'Manage kubeconfig', zh_cn: '管理 kubeconfig' }, subs: [{ name: 'get-contexts' }, { name: 'use-context' }, { name: 'current-context' }, { name: 'set-context' }, { name: 'view' }] },
      { name: 'top', desc: { en: 'Show resource usage', zh_cn: '查看资源占用' }, subs: [{ name: 'node' }, { name: 'pod' }] },
      { name: 'run', desc: { en: 'Run a pod image', zh_cn: '运行 Pod' } },
      { name: 'create', desc: { en: 'Create a resource', zh_cn: '创建资源' }, subs: [{ name: 'deployment' }, { name: 'service' }, { name: 'configmap' }, { name: 'secret' }, { name: 'namespace' }, { name: 'job' }] },
      { name: 'expose', desc: { en: 'Expose a deployment as a service', zh_cn: '暴露服务' } },
      { name: 'label', desc: { en: 'Update labels', zh_cn: '更新标签' } },
      { name: 'annotate', desc: { en: 'Update annotations', zh_cn: '更新注解' } },
      { name: 'patch', desc: { en: 'Update fields of a resource', zh_cn: '局部更新资源' }, flags: [{ name: 'patch', short: 'p', value: true }] },
      { name: 'cordon', desc: { en: 'Mark a node unschedulable', zh_cn: '节点设为不可调度' } },
      { name: 'uncordon', desc: { en: 'Mark a node schedulable', zh_cn: '节点恢复调度' } },
      { name: 'drain', desc: { en: 'Evict pods from a node', zh_cn: '驱逐节点上的 Pod' } },
      { name: 'cluster-info', desc: { en: 'Show cluster information', zh_cn: '集群信息' } },
    ],
    flags: [{ name: 'namespace', short: 'n', value: true }, { name: 'context', value: true }, { name: 'kubeconfig', value: true }],
  },
  {
    name: 'npm',
    desc: { en: 'Node.js package manager', zh_cn: 'Node.js 包管理器' },
    subs: [
      { name: 'install', desc: { en: 'Install dependencies', zh_cn: '安装依赖' }, flags: [{ name: 'save-dev', short: 'D' }, { name: 'global', short: 'g' }] },
      { name: 'run', desc: { en: 'Run a package script', zh_cn: '运行脚本' }, flags: [{ name: 'silent', short: 's' }] },
      { name: 'init', desc: { en: 'Create package.json', zh_cn: '初始化项目' }, flags: [{ name: 'yes', short: 'y' }] },
      { name: 'start' },
      { name: 'test' },
      { name: 'build' },
      { name: 'publish', desc: { en: 'Publish a package', zh_cn: '发布包' } },
      { name: 'update', desc: { en: 'Update dependencies', zh_cn: '更新依赖' } },
      { name: 'uninstall', desc: { en: 'Remove packages', zh_cn: '卸载包' }, flags: [{ name: 'save-dev', short: 'D' }, { name: 'global', short: 'g' }] },
      { name: 'ci', desc: { en: 'Clean install from lockfile', zh_cn: '按 lockfile 全新安装' } },
      { name: 'audit', desc: { en: 'Check for vulnerabilities', zh_cn: '安全审计' }, flags: [{ name: 'fix' }] },
      { name: 'outdated', desc: { en: 'List outdated packages', zh_cn: '查看过期依赖' } },
      { name: 'ls', desc: { en: 'List installed packages', zh_cn: '列出依赖' } },
      { name: 'exec', desc: { en: 'Run a package binary', zh_cn: '执行包命令' } },
    ],
  },
  {
    name: 'pnpm',
    desc: { en: 'Fast Node.js package manager', zh_cn: 'Node.js 包管理器' },
    subs: [
      { name: 'install', desc: { en: 'Install dependencies', zh_cn: '安装依赖' }, flags: [{ name: 'save-dev', short: 'D' }, { name: 'global', short: 'g' }] },
      { name: 'add', desc: { en: 'Install packages', zh_cn: '安装包' }, flags: [{ name: 'save-dev', short: 'D' }, { name: 'global', short: 'g' }] },
      { name: 'remove', desc: { en: 'Remove packages', zh_cn: '移除包' } },
      { name: 'run', desc: { en: 'Run a package script', zh_cn: '运行脚本' } },
      { name: 'dev', desc: { en: 'Run the dev script', zh_cn: '运行 dev 脚本' } },
      { name: 'build' },
      { name: 'test' },
      { name: 'dlx', desc: { en: 'Run a package without installing', zh_cn: '临时执行包命令' } },
      { name: 'update', desc: { en: 'Update dependencies', zh_cn: '更新依赖' } },
      { name: 'store', desc: { en: 'Manage the content-addressable store', zh_cn: '管理包仓库' } },
    ],
  },
  {
    name: 'yarn',
    desc: { en: 'Node.js package manager', zh_cn: 'Node.js 包管理器' },
    subs: [
      { name: 'install' },
      { name: 'add', desc: { en: 'Install packages', zh_cn: '安装包' }, flags: [{ name: 'dev', short: 'D' }] },
      { name: 'remove', desc: { en: 'Remove packages', zh_cn: '移除包' } },
      { name: 'run', desc: { en: 'Run a package script', zh_cn: '运行脚本' } },
      { name: 'dev', desc: { en: 'Run the dev script', zh_cn: '运行 dev 脚本' } },
      { name: 'build' },
      { name: 'test' },
      { name: 'upgrade', desc: { en: 'Update dependencies', zh_cn: '更新依赖' } },
      { name: 'cache', desc: { en: 'Manage the package cache', zh_cn: '管理缓存' } },
    ],
  },
  {
    name: 'pip',
    desc: { en: 'Python package manager', zh_cn: 'Python 包管理器' },
    subs: [
      { name: 'install', desc: { en: 'Install packages', zh_cn: '安装包' }, flags: [{ name: 'user' }, { name: 'requirement', short: 'r', value: true }, { name: 'upgrade' }] },
      { name: 'uninstall', desc: { en: 'Remove packages', zh_cn: '卸载包' }, flags: [{ name: 'yes', short: 'y' }] },
      { name: 'list', desc: { en: 'List packages', zh_cn: '列出包' }, flags: [{ name: 'outdated', short: 'o' }] },
      { name: 'show', desc: { en: 'Show package details', zh_cn: '查看包信息' } },
      { name: 'freeze', desc: { en: 'Output installed versions', zh_cn: '输出已装版本' } },
    ],
  },
  { name: 'python', desc: { en: 'Python interpreter', zh_cn: 'Python 解释器' }, flags: [{ name: 'module', short: 'm', value: true, desc: { en: 'Run a module', zh_cn: '运行模块' } }, { name: 'command', short: 'c', value: true }, { name: 'version', short: 'V' }, { name: 'install', short: 'i' }] },
  { name: 'python3', desc: { en: 'Python 3 interpreter', zh_cn: 'Python 3 解释器' }, flags: [{ name: 'module', short: 'm', value: true }, { name: 'command', short: 'c', value: true }, { name: 'version', short: 'V' }, { name: 'install', short: 'i' }] },
  { name: 'node', desc: { en: 'Run Node.js', zh_cn: 'Node.js 运行时' }, flags: [{ name: 'eval', short: 'e', value: true }, { name: 'version', short: 'v' }] },
  {
    name: 'go',
    desc: { en: 'Go toolchain', zh_cn: 'Go 工具链' },
    subs: [
      { name: 'build', desc: { en: 'Compile packages', zh_cn: '编译' }, flags: [{ name: 'output', short: 'o', value: true }] },
      { name: 'run', desc: { en: 'Compile and run', zh_cn: '编译并运行' } },
      { name: 'test', desc: { en: 'Run tests', zh_cn: '运行测试' }, flags: [{ name: 'verbose', short: 'v' }, { name: 'run', value: true }] },
      { name: 'get', desc: { en: 'Add and install packages', zh_cn: '获取依赖包' }, flags: [{ name: 'update', short: 'u' }] },
      { name: 'mod', desc: { en: 'Module maintenance', zh_cn: '模块管理' }, subs: [{ name: 'init' }, { name: 'tidy' }, { name: 'download' }, { name: 'edit' }, { name: 'vendor' }] },
      { name: 'fmt', desc: { en: 'Format package sources', zh_cn: '格式化代码' } },
      { name: 'vet', desc: { en: 'Report suspicious code', zh_cn: '静态检查' } },
      { name: 'install', desc: { en: 'Compile and install packages', zh_cn: '编译并安装' } },
      { name: 'clean', desc: { en: 'Remove build cache', zh_cn: '清理构建缓存' }, flags: [{ name: 'cache' }, { name: 'modcache' }] },
      { name: 'version', desc: { en: 'Show Go version', zh_cn: '查看版本' } },
    ],
  },
  {
    name: 'helm',
    desc: { en: 'Kubernetes package manager', zh_cn: 'Kubernetes 包管理器' },
    subs: [
      { name: 'install', desc: { en: 'Install a chart', zh_cn: '安装 chart' }, flags: [{ name: 'namespace', short: 'n', value: true }, { name: 'generate-name' }, { name: 'wait' }, { name: 'create-namespace' }] },
      { name: 'upgrade', desc: { en: 'Upgrade a release', zh_cn: '升级 release' }, flags: [{ name: 'install', short: 'i' }, { name: 'namespace', short: 'n', value: true }, { name: 'wait' }] },
      { name: 'uninstall', desc: { en: 'Uninstall a release', zh_cn: '卸载 release' }, flags: [{ name: 'namespace', short: 'n', value: true }] },
      { name: 'list', desc: { en: 'List releases', zh_cn: '列出 release' }, flags: [{ name: 'namespace', short: 'n', value: true }, { name: 'all-namespaces', short: 'A' }] },
      { name: 'repo', desc: { en: 'Manage chart repositories', zh_cn: '仓库管理' }, subs: [{ name: 'add' }, { name: 'remove' }, { name: 'update' }, { name: 'list' }] },
      { name: 'template', desc: { en: 'Render templates locally', zh_cn: '本地渲染模板' } },
      { name: 'show', desc: { en: 'Show a chart\'s details', zh_cn: '查看 chart 信息' }, subs: [{ name: 'values' }, { name: 'chart' }, { name: 'readme' }] },
      { name: 'status', desc: { en: 'Show release status', zh_cn: '查看 release 状态' } },
      { name: 'rollback', desc: { en: 'Roll back a release', zh_cn: '回滚 release' } },
      { name: 'search', desc: { en: 'Search charts', zh_cn: '搜索 chart' }, subs: [{ name: 'hub' }, { name: 'repo' }] },
      { name: 'pull', desc: { en: 'Download a chart', zh_cn: '下载 chart' } },
    ],
  },
  {
    name: 'terraform',
    desc: { en: 'Infrastructure as code', zh_cn: '基础设施即代码' },
    subs: [
      { name: 'init', desc: { en: 'Initialize a working directory', zh_cn: '初始化工作目录' }, flags: [{ name: 'upgrade' }, { name: 'reconfigure' }] },
      { name: 'plan', desc: { en: 'Preview changes', zh_cn: '预览变更' }, flags: [{ name: 'out', value: true }, { name: 'var', value: true }] },
      { name: 'apply', desc: { en: 'Apply changes', zh_cn: '应用变更' }, flags: [{ name: 'auto-approve' }, { name: 'var', value: true }] },
      { name: 'destroy', desc: { en: 'Destroy infrastructure', zh_cn: '销毁资源' }, flags: [{ name: 'auto-approve' }] },
      { name: 'fmt', desc: { en: 'Rewrite config files', zh_cn: '格式化配置' }, flags: [{ name: 'recursive', short: 'r' }, { name: 'check' }] },
      { name: 'validate', desc: { en: 'Validate configuration', zh_cn: '校验配置' } },
      { name: 'workspace', desc: { en: 'Manage workspaces', zh_cn: '工作区管理' }, subs: [{ name: 'new' }, { name: 'list' }, { name: 'select' }, { name: 'delete' }] },
      { name: 'state', desc: { en: 'Manage state', zh_cn: '状态管理' }, subs: [{ name: 'list' }, { name: 'show' }, { name: 'pull' }, { name: 'push' }, { name: 'rm' }] },
      { name: 'output', desc: { en: 'Show output values', zh_cn: '查看输出值' } },
    ],
  },

  // ── Text & data processing ──
  { name: 'tr', desc: { en: 'Translate or delete characters', zh_cn: '转换或删除字符' }, flags: [{ name: 'delete', short: 'd', value: true }, { name: 'complement', short: 'c' }, { name: 'squeeze-repeats', short: 's' }] },
  { name: 'tac', desc: { en: 'Print lines in reverse', zh_cn: '逆序输出文件' } },
  { name: 'rev', desc: { en: 'Reverse characters per line', zh_cn: '每行字符反转' } },
  { name: 'nl', desc: { en: 'Number lines of files', zh_cn: '显示行号输出' }, flags: [{ name: 'body-numbering', short: 'b', value: true }] },
  { name: 'paste', desc: { en: 'Merge lines of files', zh_cn: '合并文件行' }, flags: [{ name: 'delimiters', short: 'd', value: true }, { name: 'serial', short: 's' }] },
  { name: 'join', desc: { en: 'Join lines on a common field', zh_cn: '按共同字段连接' }, flags: [{ name: 'field1', short: '1', value: true }, { name: 'field2', short: '2', value: true }] },
  { name: 'comm', desc: { en: 'Compare two sorted files line by line', zh_cn: '逐行比较两个已排序文件' }, flags: [{ name: '1' }, { name: '2' }, { name: '3' }] },
  { name: 'cmp', desc: { en: 'Compare two files byte by byte', zh_cn: '逐字节比较文件' }, flags: [{ name: 'quiet', short: 's' }] },
  {
    name: 'diff',
    desc: { en: 'Compare files line by line', zh_cn: '逐行比较文件' },
    flags: [
      { name: 'unified', short: 'u' },
      { name: 'recursive', short: 'r' },
      { name: 'brief', short: 'q' },
      { name: 'side-by-side', short: 'y' },
      { name: 'ignore-case', short: 'i' },
      { name: 'ignore-all-space', short: 'w' },
    ],
  },
  { name: 'patch', desc: { en: 'Apply a diff file', zh_cn: '应用补丁' }, flags: [{ name: 'strip', short: 'p', value: true }, { name: 'reverse', short: 'R' }, { name: 'input', short: 'i', value: true }] },
  { name: 'seq', desc: { en: 'Print a sequence of numbers', zh_cn: '输出数字序列' }, flags: [{ name: 'separator', short: 's', value: true }, { name: 'equal-width', short: 'w' }, { name: 'format', short: 'f', value: true }] },
  { name: 'shuf', desc: { en: 'Shuffle lines randomly', zh_cn: '随机打乱行' }, flags: [{ name: 'head-count', short: 'n', value: true }, { name: 'input-range', short: 'i', value: true }, { name: 'repeat', short: 'r' }] },
  { name: 'split', desc: { en: 'Split a file into pieces', zh_cn: '拆分文件' }, flags: [{ name: 'bytes', short: 'b', value: true }, { name: 'lines', short: 'l', value: true }, { name: 'numeric-suffixes', short: 'd' }] },
  { name: 'column', desc: { en: 'Format text into columns', zh_cn: '按列格式化' }, flags: [{ name: 'table', short: 't' }, { name: 'separator', short: 's', value: true }] },
  { name: 'strings', desc: { en: 'Print printable strings in files', zh_cn: '提取可打印字符串' }, flags: [{ name: 'bytes', short: 'n', value: true }] },
  { name: 'od', desc: { en: 'Dump files in octal and other formats', zh_cn: '八进制等方式转储' }, flags: [{ name: 'characters', short: 'c' }, { name: 'address-radix', short: 'A', value: true }] },
  { name: 'xxd', desc: { en: 'Hexadecimal dump and reverse', zh_cn: '十六进制转储' }, flags: [{ name: 'revert', short: 'r' }, { name: 'plain', short: 'p' }] },
  { name: 'base64', desc: { en: 'Base64 encode or decode', zh_cn: 'Base64 编解码' }, flags: [{ name: 'decode', short: 'd' }, { name: 'wrap', short: 'w', value: true }] },
  { name: 'md5sum', desc: { en: 'Compute MD5 checksums', zh_cn: '计算 MD5 校验和' }, flags: [{ name: 'check', short: 'c' }, { name: 'binary', short: 'b' }] },
  { name: 'sha1sum', desc: { en: 'Compute SHA-1 checksums', zh_cn: '计算 SHA-1 校验和' }, flags: [{ name: 'check', short: 'c' }] },
  { name: 'sha256sum', desc: { en: 'Compute SHA-256 checksums', zh_cn: '计算 SHA-256 校验和' }, flags: [{ name: 'check', short: 'c' }] },
  { name: 'file', desc: { en: 'Detect file type', zh_cn: '检测文件类型' }, flags: [{ name: 'brief', short: 'b' }, { name: 'mime', short: 'i' }] },
  { name: 'iconv', desc: { en: 'Convert character encodings', zh_cn: '转换字符编码' }, flags: [{ name: 'from-code', short: 'f', value: true }, { name: 'to-code', short: 't', value: true }] },
  { name: 'dos2unix', desc: { en: 'Convert line endings to Unix', zh_cn: '转换行结束符为 Unix' } },
  { name: 'unix2dos', desc: { en: 'Convert line endings to DOS', zh_cn: '转换行结束符为 DOS' } },
  { name: 'bc', desc: { en: 'Arbitrary precision calculator', zh_cn: '高精度计算器' }, flags: [{ name: 'mathlib', short: 'l' }, { name: 'quiet', short: 'q' }] },
  { name: 'basename', desc: { en: 'Strip directory from a path', zh_cn: '取文件名' }, flags: [{ name: 'suffix', short: 's', value: true }] },
  { name: 'dirname', desc: { en: 'Strip the last component of a path', zh_cn: '取目录名' } },
  { name: 'readlink', desc: { en: 'Resolve symlinks', zh_cn: '解析符号链接' }, flags: [{ name: 'canonicalize', short: 'f' }] },
  { name: 'realpath', desc: { en: 'Print the resolved path', zh_cn: '输出绝对路径' }, flags: [{ name: 'canonicalize-missing', short: 'e' }] },
  { name: 'mktemp', desc: { en: 'Create a temporary file or directory', zh_cn: '创建临时文件/目录' }, flags: [{ name: 'directory', short: 'd' }] },
  { name: 'stat', desc: { en: 'Show file status', zh_cn: '查看文件状态' }, flags: [{ name: 'format', short: 'c', value: true }, { name: 'file-system', short: 'f' }] },
  { name: 'tree', desc: { en: 'List directory tree', zh_cn: '树形列出目录' }, flags: [{ name: 'level', short: 'L', value: true }, { name: 'all', short: 'a' }, { name: 'dirs-only', short: 'd' }, { name: 'human', short: 'h' }] },
  { name: 'dd', desc: { en: 'Copy and convert raw data', zh_cn: '底层复制与转换' } },
  { name: 'shred', desc: { en: 'Securely delete a file', zh_cn: '安全删除文件' }, flags: [{ name: 'remove', short: 'u' }, { name: 'iterations', short: 'n', value: true }, { name: 'zero', short: 'z' }] },
  { name: 'truncate', desc: { en: 'Shrink or extend a file', zh_cn: '缩放文件大小' }, flags: [{ name: 'size', short: 's', value: true }] },
  { name: 'install', desc: { en: 'Copy files and set attributes', zh_cn: '复制并设置属性' }, flags: [{ name: 'directory', short: 'd' }, { name: 'mode', short: 'm', value: true }] },
  { name: 'sync', desc: { en: 'Flush file system buffers', zh_cn: '刷新文件系统缓冲' } },

  // ── More compression ──
  { name: 'bzip2', desc: { en: 'Compress with bzip2', zh_cn: 'bzip2 压缩' }, flags: [{ name: 'decompress', short: 'd' }, { name: 'keep', short: 'k' }] },
  { name: 'xz', desc: { en: 'Compress with xz', zh_cn: 'xz 压缩' }, flags: [{ name: 'decompress', short: 'd' }, { name: 'keep', short: 'k' }, { name: 'extreme', short: 'e' }] },
  { name: 'zstd', desc: { en: 'Compress with zstd', zh_cn: 'zstd 压缩' }, flags: [{ name: 'decompress', short: 'd' }, { name: 'keep', short: 'k' }, { name: 'recursive', short: 'r' }] },
  {
    name: '7z',
    desc: { en: 'High compression file archiver', zh_cn: '高压缩比归档工具' },
    args: [
      { text: 'x', desc: { en: 'Extract with full paths', zh_cn: '完整路径解压' } },
      { text: 'e', desc: { en: 'Extract flat', zh_cn: '解压到当前目录' } },
      { text: 'a', desc: { en: 'Add to archive', zh_cn: '添加到归档' } },
      { text: 'd', desc: { en: 'Delete from archive', zh_cn: '从归档删除' } },
      { text: 'l', desc: { en: 'List contents', zh_cn: '列出内容' } },
      { text: 't', desc: { en: 'Test integrity', zh_cn: '测试完整性' } },
    ],
  },
  { name: 'unrar', desc: { en: 'Extract RAR archives', zh_cn: '解压 RAR 归档' }, flags: [{ name: 'extract', short: 'x' }, { name: 'list', short: 'l' }] },

  // ── Processes & jobs ──
  { name: 'pgrep', desc: { en: 'Find processes by pattern', zh_cn: '按模式查找进程' }, flags: [{ name: 'list-name', short: 'l' }, { name: 'full', short: 'f' }, { name: 'user', short: 'u', value: true }] },
  { name: 'pkill', desc: { en: 'Kill processes by pattern', zh_cn: '按模式终止进程' }, flags: [{ name: 'signal', value: true }, { name: 'full', short: 'f' }, { name: 'user', short: 'u', value: true }] },
  { name: 'pstree', desc: { en: 'Show processes as a tree', zh_cn: '树形显示进程' }, flags: [{ name: 'show-pids', short: 'p' }, { name: 'all-users', short: 'a' }] },
  { name: 'pidof', desc: { en: 'Find the PID of a running program', zh_cn: '查找运行程序的 PID' } },
  { name: 'nice', desc: { en: 'Run with modified scheduling priority', zh_cn: '以指定优先级运行' }, flags: [{ name: 'adjustment', short: 'n', value: true }] },
  { name: 'renice', desc: { en: 'Alter priority of running processes', zh_cn: '调整运行中进程优先级' }, flags: [{ name: 'priority', short: 'n', value: true }, { name: 'pid', short: 'p' }] },
  { name: 'nohup', desc: { en: 'Run a command immune to hangups', zh_cn: '挂断免疫运行命令' } },
  { name: 'timeout', desc: { en: 'Run a command with a time limit', zh_cn: '限时运行命令' }, flags: [{ name: 'kill-after', short: 'k', value: true }, { name: 'signal', short: 's', value: true }] },
  { name: 'sleep', desc: { en: 'Delay for a specified time', zh_cn: '延时等待' } },
  { name: 'strace', desc: { en: 'Trace system calls', zh_cn: '跟踪系统调用' }, flags: [{ name: 'attach', short: 'p', value: true }, { name: 'follow-forks', short: 'f' }, { name: 'summary', short: 'c' }, { name: 'output', short: 'o', value: true }] },
  { name: 'screen', desc: { en: 'Terminal multiplexer (screen)', zh_cn: '终端复用器 screen' }, flags: [{ name: 'session-name', short: 'S', value: true }, { name: 'list', short: 'ls' }, { name: 'reattach', short: 'r', value: true }, { name: 'detach', short: 'd' }] },
  {
    name: 'tmux',
    desc: { en: 'Terminal multiplexer (tmux)', zh_cn: '终端复用器 tmux' },
    subs: [
      { name: 'new', desc: { en: 'New session (new-session)', zh_cn: '新建会话' }, flags: [{ name: 'detached', short: 'd' }, { name: 'session-name', short: 's', value: true }] },
      { name: 'attach', desc: { en: 'Attach to a session', zh_cn: '接入会话' }, flags: [{ name: 'target-session', short: 't', value: true }] },
      { name: 'ls', desc: { en: 'List sessions', zh_cn: '列出会话' } },
      { name: 'kill-session', desc: { en: 'Kill a session', zh_cn: '结束会话' } },
      { name: 'split-window', desc: { en: 'Split a pane', zh_cn: '分割窗格' }, flags: [{ name: 'horizontal', short: 'h' }, { name: 'vertical', short: 'v' }] },
      { name: 'send-keys', desc: { en: 'Send keys to a pane', zh_cn: '向窗格发送按键' } },
    ],
  },

  // ── System info & users ──
  { name: 'id', desc: { en: 'Print user identity', zh_cn: '显示用户身份' }, flags: [{ name: 'user', short: 'u' }, { name: 'groups', short: 'G' }] },
  { name: 'groups', desc: { en: 'Print group memberships', zh_cn: '显示所属用户组' } },
  { name: 'w', desc: { en: 'Show who is logged on and what they do', zh_cn: '查看登录用户及活动' } },
  { name: 'who', desc: { en: 'Show who is logged on', zh_cn: '查看登录用户' } },
  { name: 'last', desc: { en: 'Show recent logins', zh_cn: '查看最近登录记录' }, flags: [{ name: 'number', short: 'n', value: true }] },
  { name: 'dmesg', desc: { en: 'Print kernel ring buffer', zh_cn: '查看内核日志' }, flags: [{ name: 'follow', short: 'w' }, { name: 'human', short: 'T' }, { name: 'clear', short: 'C' }] },
  { name: 'nproc', desc: { en: 'Print number of processing units', zh_cn: '显示 CPU 核心数' }, flags: [{ name: 'all' }] },
  { name: 'lscpu', desc: { en: 'Show CPU architecture details', zh_cn: '查看 CPU 信息' }, flags: [{ name: 'extended', short: 'e' }] },
  { name: 'lsusb', desc: { en: 'List USB devices', zh_cn: '列出 USB 设备' }, flags: [{ name: 'tree', short: 't' }, { name: 'verbose', short: 'v' }] },
  { name: 'lspci', desc: { en: 'List PCI devices', zh_cn: '列出 PCI 设备' }, flags: [{ name: 'tree', short: 't' }, { name: 'verbose', short: 'v' }] },
  { name: 'lsmod', desc: { en: 'Show loaded kernel modules', zh_cn: '显示已加载内核模块' } },
  { name: 'vmstat', desc: { en: 'Report virtual memory statistics', zh_cn: '虚拟内存统计' }, flags: [{ name: 'stats', short: 's' }, { name: 'active', short: 'a' }] },
  { name: 'iostat', desc: { en: 'Report CPU and I/O statistics', zh_cn: 'CPU 与 I/O 统计' }, flags: [{ name: 'extended', short: 'x' }, { name: 'device', short: 'd' }, { name: 'megabytes', short: 'm' }] },
  { name: 'iotop', desc: { en: 'Live I/O usage monitor', zh_cn: '实时 I/O 监控' }, flags: [{ name: 'only', short: 'o' }, { name: 'accumulated', short: 'a' }, { name: 'delay', short: 'd', value: true }] },
  { name: 'htop', desc: { en: 'Interactive process viewer', zh_cn: '交互式进程查看器' }, flags: [{ name: 'delay', short: 'd', value: true }, { name: 'user', short: 'u', value: true }, { name: 'tree', short: 't' }] },
  { name: 'hostname', desc: { en: 'Show or set the hostname', zh_cn: '查看或设置主机名' } },
  { name: 'hostnamectl', desc: { en: 'Manage the system hostname', zh_cn: '管理主机名' }, subs: [{ name: 'status' }, { name: 'set-hostname', desc: { en: 'Set the hostname', zh_cn: '设置主机名' } }] },
  { name: 'timedatectl', desc: { en: 'Manage system time and timezone', zh_cn: '管理时间与时区' }, subs: [{ name: 'status' }, { name: 'set-timezone', desc: { en: 'Set the timezone', zh_cn: '设置时区' } }, { name: 'set-ntp', desc: { en: 'Enable NTP sync', zh_cn: '开关 NTP 同步' } }] },
  { name: 'groupadd', desc: { en: 'Create a group', zh_cn: '创建用户组' }, flags: [{ name: 'gid', short: 'g', value: true }] },
  { name: 'chsh', desc: { en: 'Change the login shell', zh_cn: '修改登录 Shell' }, flags: [{ name: 'shell', short: 's', value: true }] },
  { name: 'sudo', desc: { en: 'Execute a command as another user', zh_cn: '以其他用户身份执行' }, flags: [{ name: 'login', short: 'i' }, { name: 'shell', short: 's' }, { name: 'user', short: 'u', value: true }, { name: 'list', short: 'l' }] },
  { name: 'sysctl', desc: { en: 'Read and write kernel parameters', zh_cn: '读写内核参数' }, flags: [{ name: 'all', short: 'a' }, { name: 'write', short: 'w', value: true }] },
  { name: 'env', desc: { en: 'Run with a modified environment', zh_cn: '以修改的环境运行' }, flags: [{ name: 'ignore-environment', short: 'i' }, { name: 'unset', short: 'u', value: true }] },
  { name: 'printenv', desc: { en: 'Print environment variables', zh_cn: '输出环境变量' } },
  { name: 'man', desc: { en: 'Show manual pages', zh_cn: '查看手册页' }, flags: [{ name: 'apropos', short: 'k', value: true }, { name: 'whatis', short: 'f' }] },
  { name: 'tldr', desc: { en: 'Simplified man pages with examples', zh_cn: '简化版手册与示例' } },
  { name: 'cal', desc: { en: 'Show a calendar', zh_cn: '显示日历' }, flags: [{ name: 'three', short: '3' }, { name: 'monday', short: 'm' }] },

  // ── Disks & storage ──
  { name: 'fdisk', desc: { en: 'Partition table manipulator', zh_cn: '分区表管理' }, flags: [{ name: 'list', short: 'l' }] },
  { name: 'parted', desc: { en: 'Partition manager', zh_cn: '分区管理' }, flags: [{ name: 'list', short: 'l' }, { name: 'script', short: 's' }] },
  { name: 'mkfs', desc: { en: 'Build a filesystem', zh_cn: '创建文件系统' }, flags: [{ name: 'type', short: 't', value: true }] },
  { name: 'e2fsck', desc: { en: 'Check an ext filesystem', zh_cn: '检查 ext 文件系统' }, flags: [{ name: 'force', short: 'f' }, { name: 'yes', short: 'y' }] },
  { name: 'tune2fs', desc: { en: 'Adjust ext filesystem parameters', zh_cn: '调整 ext 文件系统参数' }, flags: [{ name: 'list', short: 'l' }] },
  { name: 'resize2fs', desc: { en: 'Resize an ext filesystem', zh_cn: '调整 ext 文件系统大小' } },
  { name: 'fstrim', desc: { en: 'Trim free space on SSDs', zh_cn: 'SSD 空间回收' }, flags: [{ name: 'all', short: 'a' }, { name: 'verbose', short: 'v' }] },
  { name: 'blkid', desc: { en: 'Locate and print block device attributes', zh_cn: '查看块设备属性' } },
  { name: 'swapon', desc: { en: 'Enable swap space', zh_cn: '启用交换分区' }, flags: [{ name: 'all', short: 'a' }, { name: 'summary', short: 's' }] },
  { name: 'swapoff', desc: { en: 'Disable swap space', zh_cn: '停用交换分区' }, flags: [{ name: 'all', short: 'a' }] },
  { name: 'hdparm', desc: { en: 'Get or set disk parameters', zh_cn: '查看或设置磁盘参数' }, flags: [{ name: 'identify', short: 'i' }, { name: 'timing', short: 't' }, { name: 'cached-timing', short: 'T' }] },
  { name: 'smartctl', desc: { en: 'Control and monitor SMART disks', zh_cn: 'SMART 磁盘监控' }, flags: [{ name: 'all', short: 'a' }, { name: 'health', short: 'H' }, { name: 'info', short: 'i' }] },
  { name: 'pvs', desc: { en: 'Report LVM physical volumes', zh_cn: '查看 LVM 物理卷' } },
  { name: 'lvs', desc: { en: 'Report LVM logical volumes', zh_cn: '查看 LVM 逻辑卷' } },

  // ── Package managers ──
  {
    name: 'apt',
    desc: { en: 'Debian package manager', zh_cn: 'Debian 包管理器' },
    subs: [
      { name: 'update', desc: { en: 'Refresh package lists', zh_cn: '刷新软件源' } },
      { name: 'upgrade', desc: { en: 'Upgrade packages', zh_cn: '升级软件包' }, flags: [{ name: 'yes', short: 'y' }] },
      { name: 'install', desc: { en: 'Install packages', zh_cn: '安装软件包' }, flags: [{ name: 'yes', short: 'y' }] },
      { name: 'remove', desc: { en: 'Remove packages', zh_cn: '卸载软件包' }, flags: [{ name: 'yes', short: 'y' }] },
      { name: 'purge', desc: { en: 'Remove with configuration', zh_cn: '卸载并删除配置' } },
      { name: 'search', desc: { en: 'Search packages', zh_cn: '搜索软件包' } },
      { name: 'show', desc: { en: 'Show package details', zh_cn: '查看包详情' } },
      { name: 'list', desc: { en: 'List packages', zh_cn: '列出软件包' } },
      { name: 'autoremove', desc: { en: 'Remove unneeded packages', zh_cn: '清理无用依赖' } },
      { name: 'full-upgrade', desc: { en: 'Upgrade with removals', zh_cn: '升级（含移除）' } },
    ],
  },
  {
    name: 'apt-get',
    desc: { en: 'Debian package tool (scripting)', zh_cn: 'Debian 包管理工具（脚本用）' },
    subs: [
      { name: 'update' },
      { name: 'upgrade' },
      { name: 'install', flags: [{ name: 'yes', short: 'y' }] },
      { name: 'remove', flags: [{ name: 'yes', short: 'y' }] },
      { name: 'dist-upgrade' },
      { name: 'autoremove' },
    ],
  },
  { name: 'dpkg', desc: { en: 'Debian package file tool', zh_cn: 'Debian 包文件工具' }, flags: [{ name: 'install', short: 'i' }, { name: 'remove', short: 'r' }, { name: 'list', short: 'l' }, { name: 'status', short: 's' }] },
  {
    name: 'yum',
    desc: { en: 'RHEL package manager', zh_cn: 'RHEL 包管理器' },
    subs: [
      { name: 'install', flags: [{ name: 'assumeyes', short: 'y' }] },
      { name: 'remove' },
      { name: 'update' },
      { name: 'upgrade' },
      { name: 'search' },
      { name: 'info' },
      { name: 'list' },
      { name: 'provides' },
      { name: 'clean' },
      { name: 'history' },
    ],
  },
  {
    name: 'dnf',
    desc: { en: 'Fedora/RHEL package manager', zh_cn: 'Fedora/RHEL 包管理器' },
    subs: [
      { name: 'install', flags: [{ name: 'assumeyes', short: 'y' }] },
      { name: 'remove' },
      { name: 'update' },
      { name: 'upgrade' },
      { name: 'search' },
      { name: 'info' },
      { name: 'list' },
      { name: 'provides' },
      { name: 'clean' },
      { name: 'history' },
    ],
  },
  { name: 'rpm', desc: { en: 'RPM package tool', zh_cn: 'RPM 包工具' }, flags: [{ name: 'install', short: 'i' }, { name: 'upgrade', short: 'U' }, { name: 'erase', short: 'e' }, { name: 'query', short: 'q' }, { name: 'all', short: 'a' }, { name: 'list', short: 'l' }, { name: 'verify', short: 'V' }] },
  {
    name: 'zypper',
    desc: { en: 'openSUSE package manager', zh_cn: 'openSUSE 包管理器' },
    subs: [
      { name: 'install', desc: { en: 'Install (in)', zh_cn: '安装（in）' } },
      { name: 'remove', desc: { en: 'Remove (rm)', zh_cn: '卸载（rm）' } },
      { name: 'update', desc: { en: 'Update (up)', zh_cn: '更新（up）' } },
      { name: 'search', desc: { en: 'Search (se)', zh_cn: '搜索（se）' } },
      { name: 'refresh', desc: { en: 'Refresh repos (ref)', zh_cn: '刷新源（ref）' } },
      { name: 'list-updates', desc: { en: 'List updates (lu)', zh_cn: '列出更新（lu）' } },
    ],
  },
  {
    name: 'pacman',
    desc: { en: 'Arch package manager', zh_cn: 'Arch 包管理器' },
    flags: [
      { name: 'sync', short: 'S', desc: { en: 'Install/sync packages', zh_cn: '安装/同步包' } },
      { name: 'remove', short: 'R', desc: { en: 'Remove packages', zh_cn: '卸载包' } },
      { name: 'query', short: 'Q', desc: { en: 'Query installed', zh_cn: '查询已安装' } },
      { name: 'upgrade', short: 'U' },
      { name: 'refresh', short: 'y', desc: { en: 'Refresh databases', zh_cn: '刷新数据库' } },
      { name: 'search', short: 's' },
      { name: 'sysupgrade', short: 'u' },
      { name: 'clean', short: 'c' },
    ],
  },
  {
    name: 'apk',
    desc: { en: 'Alpine package manager', zh_cn: 'Alpine 包管理器' },
    subs: [
      { name: 'add', flags: [{ name: 'no-cache' }] },
      { name: 'del' },
      { name: 'update' },
      { name: 'upgrade' },
      { name: 'search' },
      { name: 'info' },
    ],
  },
  {
    name: 'brew',
    desc: { en: 'macOS/Linux package manager', zh_cn: 'macOS/Linux 包管理器' },
    subs: [
      { name: 'install' },
      { name: 'uninstall' },
      { name: 'update' },
      { name: 'upgrade' },
      { name: 'search' },
      { name: 'list' },
      { name: 'info' },
      { name: 'services' },
      { name: 'doctor' },
    ],
  },
  {
    name: 'snap',
    desc: { en: 'Snap package manager', zh_cn: 'Snap 包管理器' },
    subs: [
      { name: 'install' },
      { name: 'remove' },
      { name: 'refresh' },
      { name: 'list' },
      { name: 'find' },
      { name: 'info' },
    ],
  },
  {
    name: 'flatpak',
    desc: { en: 'Flatpak package manager', zh_cn: 'Flatpak 包管理器' },
    subs: [
      { name: 'install' },
      { name: 'uninstall' },
      { name: 'update' },
      { name: 'search' },
      { name: 'list' },
      { name: 'info' },
      { name: 'remote' },
    ],
  },
  {
    name: 'gem',
    desc: { en: 'Ruby package manager', zh_cn: 'Ruby 包管理器' },
    subs: [
      { name: 'install' },
      { name: 'uninstall' },
      { name: 'update' },
      { name: 'list' },
      { name: 'search' },
    ],
  },
  {
    name: 'cargo',
    desc: { en: 'Rust package manager and build tool', zh_cn: 'Rust 包管理与构建工具' },
    subs: [
      { name: 'build', desc: { en: 'Compile the project', zh_cn: '编译项目' } },
      { name: 'run', desc: { en: 'Build and run', zh_cn: '构建并运行' } },
      { name: 'test', desc: { en: 'Run tests', zh_cn: '运行测试' } },
      { name: 'new', desc: { en: 'Create a new project', zh_cn: '新建项目' } },
      { name: 'add', desc: { en: 'Add a dependency', zh_cn: '添加依赖' } },
      { name: 'install', desc: { en: 'Install a binary', zh_cn: '安装二进制' } },
      { name: 'update', desc: { en: 'Update dependencies', zh_cn: '更新依赖' } },
      { name: 'search' },
      { name: 'publish' },
    ],
  },
  {
    name: 'composer',
    desc: { en: 'PHP dependency manager', zh_cn: 'PHP 依赖管理器' },
    subs: [
      { name: 'install' },
      { name: 'update' },
      { name: 'require' },
      { name: 'remove' },
      { name: 'show' },
    ],
  },
  {
    name: 'mvn',
    desc: { en: 'Java build tool', zh_cn: 'Java 构建工具' },
    subs: [
      { name: 'clean' },
      { name: 'compile' },
      { name: 'install' },
      { name: 'package' },
      { name: 'test' },
      { name: 'deploy' },
    ],
  },
  {
    name: 'gradle',
    desc: { en: 'JVM build tool', zh_cn: 'JVM 构建工具' },
    subs: [
      { name: 'build' },
      { name: 'test' },
      { name: 'clean' },
      { name: 'run' },
      { name: 'assemble' },
    ],
  },
  {
    name: 'dotnet',
    desc: { en: '.NET CLI', zh_cn: '.NET 命令行工具' },
    subs: [
      { name: 'build' },
      { name: 'run' },
      { name: 'test' },
      { name: 'new' },
      { name: 'add' },
      { name: 'publish' },
      { name: 'restore' },
    ],
  },

  // ── Build & dev tools ──
  { name: 'make', desc: { en: 'Run build targets', zh_cn: '运行构建目标' }, flags: [{ name: 'directory', short: 'C', value: true }, { name: 'jobs', short: 'j', value: true }, { name: 'file', short: 'f', value: true }] },
  { name: 'cmake', desc: { en: 'Cross-platform build generator', zh_cn: '跨平台构建工具' }, flags: [{ name: 'source-dir', short: 'S', value: true }, { name: 'build-dir', short: 'B', value: true }, { name: 'build', value: true }, { name: 'generator', short: 'G', value: true }] },
  { name: 'gcc', desc: { en: 'GNU C compiler', zh_cn: 'GNU C 编译器' }, flags: [{ name: 'output', short: 'o', value: true }, { name: 'compile', short: 'c' }, { name: 'debug', short: 'g' }, { name: 'optimize', short: 'O', value: true }, { name: 'Wall' }, { name: 'include', short: 'I', value: true }, { name: 'library', short: 'l', value: true }, { name: 'library-path', short: 'L', value: true }] },
  { name: 'g++', desc: { en: 'GNU C++ compiler', zh_cn: 'GNU C++ 编译器' }, flags: [{ name: 'output', short: 'o', value: true }, { name: 'compile', short: 'c' }, { name: 'debug', short: 'g' }, { name: 'optimize', short: 'O', value: true }, { name: 'Wall' }] },
  { name: 'java', desc: { en: 'Java application launcher', zh_cn: 'Java 应用启动器' }, flags: [{ name: 'jar' }, { name: 'classpath', short: 'cp', value: true }, { name: 'version' }, { name: 'max-heap', short: 'Xmx', value: true }] },
  { name: 'npx', desc: { en: 'Run package binaries', zh_cn: '执行包命令' }, flags: [{ name: 'yes', short: 'y' }, { name: 'package', short: 'p', value: true }] },
  {
    name: 'gh',
    desc: { en: 'GitHub CLI', zh_cn: 'GitHub 命令行工具' },
    subs: [
      {
        name: 'pr',
        desc: { en: 'Pull requests', zh_cn: '拉取请求' },
        subs: [
          { name: 'list' }, { name: 'create' }, { name: 'checkout' }, { name: 'merge' }, { name: 'view' },
        ],
      },
      {
        name: 'issue',
        desc: { en: 'Issues', zh_cn: '议题' },
        subs: [
          { name: 'list' }, { name: 'create' }, { name: 'close' }, { name: 'view' },
        ],
      },
      {
        name: 'repo',
        desc: { en: 'Repositories', zh_cn: '仓库' },
        subs: [
          { name: 'clone' }, { name: 'create' }, { name: 'view' },
        ],
      },
      {
        name: 'release',
        desc: { en: 'Releases', zh_cn: '发布' },
        subs: [
          { name: 'create' }, { name: 'list' }, { name: 'download' }, { name: 'view' },
        ],
      },
      { name: 'auth', desc: { en: 'Authentication', zh_cn: '登录认证' }, subs: [{ name: 'login' }, { name: 'logout' }, { name: 'status' }] },
    ],
  },
  { name: 'sqlite3', desc: { en: 'SQLite database shell', zh_cn: 'SQLite 命令行客户端' } },
  { name: 'mysql', desc: { en: 'MySQL client', zh_cn: 'MySQL 客户端' }, flags: [{ name: 'user', short: 'u', value: true }, { name: 'password', short: 'p', value: true }, { name: 'host', short: 'h', value: true }, { name: 'port', short: 'P', value: true }, { name: 'database', short: 'D', value: true }, { name: 'execute', short: 'e', value: true }] },
  { name: 'psql', desc: { en: 'PostgreSQL client', zh_cn: 'PostgreSQL 客户端' }, flags: [{ name: 'username', short: 'U', value: true }, { name: 'host', short: 'h', value: true }, { name: 'dbname', short: 'd', value: true }, { name: 'port', short: 'p', value: true }, { name: 'command', short: 'c', value: true }, { name: 'file', short: 'f', value: true }, { name: 'list', short: 'l' }] },
  { name: 'redis-cli', desc: { en: 'Redis client', zh_cn: 'Redis 客户端' }, flags: [{ name: 'host', short: 'h', value: true }, { name: 'port', short: 'p', value: true }, { name: 'password', short: 'a', value: true }, { name: 'db', short: 'n', value: true }] },
  { name: 'mongosh', desc: { en: 'MongoDB shell', zh_cn: 'MongoDB Shell' } },
  {
    name: 'openssl',
    desc: { en: 'Cryptography toolkit', zh_cn: '密码学工具箱' },
    subs: [
      { name: 'genrsa', desc: { en: 'Generate an RSA key', zh_cn: '生成 RSA 密钥' } },
      { name: 'rsa', desc: { en: 'RSA key handling', zh_cn: 'RSA 密钥处理' } },
      { name: 'req', desc: { en: 'Certificate request', zh_cn: '证书请求' } },
      { name: 'x509', desc: { en: 'Certificate display and signing', zh_cn: '证书管理与签发' } },
      { name: 'enc', desc: { en: 'Symmetric encryption', zh_cn: '对称加密' } },
      { name: 'dgst', desc: { en: 'Message digests', zh_cn: '摘要计算' } },
      { name: 's_client', desc: { en: 'TLS client', zh_cn: 'TLS 客户端' } },
      { name: 'verify', desc: { en: 'Verify certificates', zh_cn: '验证证书' } },
      { name: 'version' },
    ],
  },
  { name: 'gpg', desc: { en: 'OpenPGP encryption and signing', zh_cn: 'OpenPGP 加密签名' }, flags: [{ name: 'encrypt', short: 'e' }, { name: 'decrypt', short: 'd' }, { name: 'gen-key' }, { name: 'list-keys' }, { name: 'export' }, { name: 'import', value: true }] },

  // ── Cloud CLIs ──
  {
    name: 'aws',
    desc: { en: 'AWS CLI', zh_cn: 'AWS 命令行工具' },
    subs: [
      {
        name: 's3',
        desc: { en: 'S3 storage', zh_cn: 'S3 存储' },
        subs: [
          { name: 'ls' }, { name: 'cp' }, { name: 'mv' }, { name: 'sync' }, { name: 'mb' }, { name: 'rb' },
        ],
      },
      { name: 'ec2', desc: { en: 'EC2 instances', zh_cn: 'EC2 实例' } },
      { name: 'iam', desc: { en: 'IAM users and roles', zh_cn: 'IAM 用户与角色' } },
      { name: 'lambda', desc: { en: 'Lambda functions', zh_cn: 'Lambda 函数' } },
      { name: 'configure', desc: { en: 'CLI configuration', zh_cn: 'CLI 配置' } },
    ],
    flags: [{ name: 'profile', value: true }, { name: 'region', value: true }, { name: 'output', value: true }],
  },
  {
    name: 'gcloud',
    desc: { en: 'Google Cloud CLI', zh_cn: 'Google Cloud 命令行工具' },
    subs: [
      { name: 'compute', desc: { en: 'Compute instances', zh_cn: '计算实例' } },
      { name: 'config', desc: { en: 'CLI configuration', zh_cn: 'CLI 配置' }, subs: [{ name: 'set' }, { name: 'list' }] },
      { name: 'auth', desc: { en: 'Authentication', zh_cn: '登录认证' }, subs: [{ name: 'login' }, { name: 'list' }] },
      { name: 'container', desc: { en: 'GKE clusters', zh_cn: 'GKE 集群' } },
      { name: 'projects', desc: { en: 'Manage projects', zh_cn: '项目管理' } },
    ],
  },
  {
    name: 'az',
    desc: { en: 'Azure CLI', zh_cn: 'Azure 命令行工具' },
    subs: [
      { name: 'login' },
      { name: 'logout' },
      { name: 'account', desc: { en: 'Subscriptions', zh_cn: '订阅管理' } },
      { name: 'group', desc: { en: 'Resource groups', zh_cn: '资源组' } },
      { name: 'vm', desc: { en: 'Virtual machines', zh_cn: '虚拟机' } },
      { name: 'storage', desc: { en: 'Storage accounts', zh_cn: '存储账户' } },
      { name: 'keyvault', desc: { en: 'Key Vault', zh_cn: '密钥保管库' } },
      { name: 'network', desc: { en: 'Networking', zh_cn: '网络' } },
    ],
  },

  // ── Editors ──
  { name: 'vim', desc: { en: 'Vi improved editor', zh_cn: 'Vi 增强编辑器' }, flags: [{ name: 'readonly', short: 'R' }, { name: 'diff', short: 'd' }] },
  { name: 'nvim', desc: { en: 'Neovim editor', zh_cn: 'Neovim 编辑器' }, flags: [{ name: 'readonly', short: 'R' }, { name: 'diff', short: 'd' }] },
  { name: 'nano', desc: { en: 'Simple terminal editor', zh_cn: '简易终端编辑器' }, flags: [{ name: 'linenumbers', short: 'l' }] },

  // ── More network tools ──
  { name: 'ifconfig', desc: { en: 'Configure network interfaces', zh_cn: '配置网络接口' }, flags: [{ name: 'all', short: 'a' }, { name: 'summary', short: 's' }] },
  { name: 'arp', desc: { en: 'Manage the ARP cache', zh_cn: '管理 ARP 缓存' }, flags: [{ name: 'all', short: 'a' }, { name: 'delete', short: 'd', value: true }, { name: 'set', short: 's', value: true }] },
  {
    name: 'route',
    desc: { en: 'Manage the IP routing table', zh_cn: '管理 IP 路由表' },
    subs: [{ name: 'add' }, { name: 'del' }],
    flags: [{ name: 'numeric', short: 'n' }],
  },
  { name: 'host', desc: { en: 'DNS lookup utility', zh_cn: 'DNS 查询工具' }, flags: [{ name: 'type', short: 't', value: true }, { name: 'all', short: 'a' }] },
  { name: 'mtr', desc: { en: 'Combined traceroute and ping', zh_cn: '路由+ping 诊断' }, flags: [{ name: 'report', short: 'r' }, { name: 'count', short: 'c', value: true }, { name: 'no-dns', short: 'n' }] },
  { name: 'nmap', desc: { en: 'Network port scanner', zh_cn: '网络端口扫描' }, flags: [{ name: 'syn-scan', short: 'sS' }, { name: 'service-version', short: 'sV' }, { name: 'ports', short: 'p', value: true }, { name: 'aggressive', short: 'A' }, { name: 'timing', short: 'T', value: true }, { name: 'no-ping', short: 'Pn' }] },
  { name: 'tcpdump', desc: { en: 'Capture network packets', zh_cn: '抓取网络数据包' }, flags: [{ name: 'interface', short: 'i', value: true }, { name: 'numeric', short: 'n' }, { name: 'count', short: 'c', value: true }, { name: 'write', short: 'w', value: true }, { name: 'read', short: 'r', value: true }, { name: 'ascii', short: 'A' }, { name: 'verbose', short: 'vv' }] },
  { name: 'iptables', desc: { en: 'IPv4 firewall rules', zh_cn: 'IPv4 防火墙规则' }, flags: [{ name: 'append', short: 'A', value: true }, { name: 'delete', short: 'D', value: true }, { name: 'insert', short: 'I', value: true }, { name: 'list', short: 'L' }, { name: 'flush', short: 'F' }, { name: 'table', short: 't', value: true }] },
  { name: 'nft', desc: { en: 'nftables firewall', zh_cn: 'nftables 防火墙' } },
  { name: 'firewall-cmd', desc: { en: 'firewalld client', zh_cn: 'firewalld 客户端' }, flags: [{ name: 'permanent' }, { name: 'add-port', value: true }, { name: 'add-service', value: true }, { name: 'remove-port', value: true }, { name: 'list-all' }, { name: 'reload' }] },
  {
    name: 'ufw',
    desc: { en: 'Uncomplicated firewall', zh_cn: '简易防火墙' },
    subs: [
      { name: 'enable' },
      { name: 'disable' },
      { name: 'status' },
      { name: 'reload' },
      { name: 'reset' },
    ],
  },
  {
    name: 'nmcli',
    desc: { en: 'NetworkManager client', zh_cn: 'NetworkManager 客户端' },
    subs: [
      { name: 'device', desc: { en: 'Interfaces', zh_cn: '网络接口' } },
      { name: 'connection', desc: { en: 'Connections', zh_cn: '网络连接' } },
      { name: 'general', desc: { en: 'Manager status', zh_cn: '管理器状态' } },
      { name: 'networking', desc: { en: 'Overall networking', zh_cn: '整体网络开关' } },
      { name: 'radio', desc: { en: 'Wi-Fi radio', zh_cn: 'Wi-Fi 开关' } },
    ],
  },
  { name: 'sftp', desc: { en: 'Interactive file transfer over SSH', zh_cn: 'SSH 交互式传输' }, flags: [{ name: 'port', short: 'P', value: true }, { name: 'identity', short: 'i', value: true }] },
  { name: 'ssh-keygen', desc: { en: 'Generate and manage SSH keys', zh_cn: '生成与管理 SSH 密钥' }, flags: [{ name: 'type', short: 't', value: true }, { name: 'bits', short: 'b', value: true }, { name: 'file', short: 'f', value: true }, { name: 'comment', short: 'C', value: true }, { name: 'remove-host', short: 'R', value: true }, { name: 'fingerprint', short: 'l' }] },
  { name: 'ssh-copy-id', desc: { en: 'Install a public key on a host', zh_cn: '安装公钥到主机' }, flags: [{ name: 'identity', short: 'i', value: true }, { name: 'port', short: 'p', value: true }] },
  { name: 'telnet', desc: { en: 'Telnet client', zh_cn: 'Telnet 客户端' } },
  { name: 'ethtool', desc: { en: 'Show or set NIC parameters', zh_cn: '查看或设置网卡参数' }, flags: [{ name: 'driver-info', short: 'i' }, { name: 'statistics', short: 'S' }] },

  // ── Misc ──
  { name: 'at', desc: { en: 'Schedule one-off tasks', zh_cn: '一次性定时任务' }, flags: [{ name: 'remove', short: 'r' }, { name: 'list', short: 'l' }] },

  // ── Shell builtins (typed constantly; directory completions are dynamic) ──
  { name: 'echo', desc: { en: 'Print text', zh_cn: '输出文本' }, flags: [{ name: 'no-newline', short: 'n' }, { name: 'escapes', short: 'e' }] },
  { name: 'printf', desc: { en: 'Formatted output', zh_cn: '格式化输出' } },
  { name: 'export', desc: { en: 'Set environment variables', zh_cn: '设置环境变量' } },
  { name: 'alias', desc: { en: 'Define command aliases', zh_cn: '定义命令别名' } },
  { name: 'unalias', desc: { en: 'Remove aliases', zh_cn: '移除别名' } },
  { name: 'source', desc: { en: 'Run a script in the current shell', zh_cn: '在当前 Shell 执行脚本' } },
  { name: 'history', desc: { en: 'Show command history', zh_cn: '查看命令历史' } },
  { name: 'type', desc: { en: 'Describe a command', zh_cn: '查看命令类型' } },
  { name: 'set', desc: { en: 'Set shell options', zh_cn: '设置 Shell 选项' } },
  { name: 'umask', desc: { en: 'Set default file permissions', zh_cn: '设置默认权限掩码' } },
  { name: 'jobs', desc: { en: 'List background jobs', zh_cn: '查看后台任务' } },
  { name: 'fg', desc: { en: 'Bring a job to the foreground', zh_cn: '任务切回前台' } },
  { name: 'bg', desc: { en: 'Resume a job in the background', zh_cn: '任务转后台运行' } },
  { name: 'wait', desc: { en: 'Wait for background jobs', zh_cn: '等待后台任务' } },

  // ── Containers & virtualization ──
  {
    name: 'podman',
    desc: { en: 'Daemonless Docker-compatible container CLI', zh_cn: '无守护进程的 Docker 兼容容器 CLI' },
    subs: [
      { name: 'ps', flags: [{ name: 'all', short: 'a' }, { name: 'quiet', short: 'q' }] },
      { name: 'images', flags: [{ name: 'all', short: 'a' }] },
      { name: 'run', desc: { en: 'Create and start a container', zh_cn: '运行容器' }, flags: [{ name: 'detach', short: 'd' }, { name: 'interactive', short: 'i' }, { name: 'tty', short: 't' }, { name: 'name', value: true }, { name: 'publish', short: 'p', value: true }, { name: 'volume', short: 'v', value: true }, { name: 'rm' }] },
      { name: 'exec', flags: [{ name: 'interactive', short: 'i' }, { name: 'tty', short: 't' }] },
      { name: 'stop' },
      { name: 'start' },
      { name: 'restart' },
      { name: 'rm', flags: [{ name: 'force', short: 'f' }] },
      { name: 'rmi', flags: [{ name: 'force', short: 'f' }] },
      { name: 'build', flags: [{ name: 'tag', short: 't', value: true }, { name: 'file', short: 'f', value: true }] },
      { name: 'pull' },
      { name: 'push' },
      { name: 'logs', flags: [{ name: 'follow', short: 'f' }, { name: 'tail', value: true }] },
      { name: 'inspect' },
      { name: 'stats' },
      { name: 'cp' },
      { name: 'tag' },
      { name: 'kube', desc: { en: 'Generate Kubernetes YAML', zh_cn: '生成 Kubernetes YAML' } },
      { name: 'generate', desc: { en: 'Generate service units', zh_cn: '生成服务单元' }, subs: [{ name: 'systemd' }] },
      { name: 'network', subs: [{ name: 'ls' }, { name: 'create' }, { name: 'rm' }] },
      { name: 'volume', subs: [{ name: 'ls' }, { name: 'create' }, { name: 'rm' }] },
      { name: 'login' },
      { name: 'logout' },
    ],
  },
  {
    name: 'skopeo',
    desc: { en: 'Work with container images on registries', zh_cn: '镜像仓库操作工具' },
    subs: [
      { name: 'copy', desc: { en: 'Copy images between registries', zh_cn: '在仓库间复制镜像' }, flags: [{ name: 'all', short: 'a' }] },
      { name: 'inspect', desc: { en: 'Inspect an image', zh_cn: '查看镜像信息' } },
      { name: 'list-tags', desc: { en: 'List tags of a repository', zh_cn: '列出仓库标签' } },
      { name: 'delete', desc: { en: 'Delete an image', zh_cn: '删除镜像' } },
      { name: 'login' },
      { name: 'logout' },
    ],
  },
  { name: 'nsenter', desc: { en: 'Enter another namespace', zh_cn: '进入其他命名空间' }, flags: [{ name: 'target', short: 't', value: true, desc: { en: 'Target PID', zh_cn: '目标进程 PID' } }, { name: 'net', short: 'n' }, { name: 'pid', short: 'p' }, { name: 'mount', short: 'm' }] },
  { name: 'rz', desc: { en: 'Receive files via ZMODEM (upload)', zh_cn: 'ZMODEM 上传文件' }, flags: [{ name: 'binary', short: 'b' }, { name: 'escape', short: 'e' }, { name: 'overwrite', short: 'y' }] },
  { name: 'sz', desc: { en: 'Send files via ZMODEM (download)', zh_cn: 'ZMODEM 下载文件' } },
  { name: 'docker-compose', desc: { en: 'Standalone Compose v1 binary', zh_cn: '独立版 Compose v1' }, flags: [{ name: 'file', short: 'f', value: true }], subs: [{ name: 'up', flags: [{ name: 'detach', short: 'd' }] }, { name: 'down' }, { name: 'ps' }, { name: 'logs', flags: [{ name: 'follow', short: 'f' }] }, { name: 'build' }, { name: 'pull' }, { name: 'restart' }, { name: 'exec' }] },

  // ── Performance diagnostics ──
  { name: 'sar', desc: { en: 'Collect and report system activity', zh_cn: '系统活动历史统计' }, flags: [{ name: 'cpu', short: 'u' }, { name: 'memory', short: 'r' }, { name: 'disk', short: 'd' }, { name: 'network', short: 'n', value: true }, { name: 'start-time', short: 's', value: true }] },
  { name: 'mpstat', desc: { en: 'Report per-processor statistics', zh_cn: '分核 CPU 统计' }, flags: [{ name: 'cpu', short: 'P', value: true }] },
  { name: 'pidstat', desc: { en: 'Statistics per process', zh_cn: '分进程统计' }, flags: [{ name: 'cpu', short: 'u' }, { name: 'memory', short: 'r' }, { name: 'io', short: 'd' }, { name: 'pid', short: 'p', value: true }] },
  { name: 'ncdu', desc: { en: 'Interactive disk usage analyzer', zh_cn: '交互式磁盘占用分析' }, flags: [{ name: 'one-file-system', short: 'x' }] },
  { name: 'btop', desc: { en: 'Modern resource monitor', zh_cn: '现代资源监控面板' } },
  { name: 'pv', desc: { en: 'Monitor pipe progress', zh_cn: '管道进度显示' }, flags: [{ name: 'rate-limit', short: 'L', value: true }] },

  // ── More network tools ──
  { name: 'iperf3', desc: { en: 'Measure network throughput', zh_cn: '网络吞吐测试' }, flags: [{ name: 'server', short: 's' }, { name: 'client', short: 'c', value: true }, { name: 'port', short: 'p', value: true }, { name: 'time', short: 't', value: true }, { name: 'udp', short: 'u' }, { name: 'reverse', short: 'R' }] },
  { name: 'socat', desc: { en: 'Multipurpose relay', zh_cn: '多功能数据中继' } },
  { name: 'whois', desc: { en: 'Query domain registration info', zh_cn: '查询域名注册信息' } },
  { name: 'wg', desc: { en: 'WireGuard configuration', zh_cn: 'WireGuard 配置工具' }, subs: [{ name: 'show' }, { name: 'genkey', desc: { en: 'Generate a private key', zh_cn: '生成私钥' } }, { name: 'pubkey', desc: { en: 'Derive a public key', zh_cn: '导出公钥' } }] },
  { name: 'mosh', desc: { en: 'Roaming SSH alternative', zh_cn: '支持漫游的 SSH 替代' }, flags: [{ name: 'port', short: 'p', value: true }] },

  // ── File permissions edge cases ──
  { name: 'chattr', desc: { en: 'Change file attributes', zh_cn: '修改文件特殊属性' }, args: [{ text: '+i', desc: { en: 'Set immutable', zh_cn: '设置不可修改' } }, { text: '-i', desc: { en: 'Clear immutable', zh_cn: '解除不可修改' } }, { text: '+a', desc: { en: 'Append only', zh_cn: '只允许追加' } }] },
  { name: 'lsattr', desc: { en: 'List file attributes', zh_cn: '查看文件特殊属性' }, flags: [{ name: 'recursive', short: 'R' }, { name: 'directory', short: 'd' }] },
  { name: 'getfacl', desc: { en: 'Show file ACLs', zh_cn: '查看 ACL 权限' }, flags: [{ name: 'recursive', short: 'R' }] },
  { name: 'setfacl', desc: { en: 'Set file ACLs', zh_cn: '设置 ACL 权限' }, flags: [{ name: 'modify', short: 'm', value: true }, { name: 'remove', short: 'x', value: true }, { name: 'remove-all', short: 'b' }, { name: 'recursive', short: 'R' }] },
  { name: 'findmnt', desc: { en: 'Find a mounted filesystem', zh_cn: '查找已挂载文件系统' }, flags: [{ name: 'noheadings', short: 'n' }, { name: 'output', short: 'o', value: true }] },
  { name: 'wipefs', desc: { en: 'Wipe filesystem signatures', zh_cn: '擦除文件系统签名' }, flags: [{ name: 'all', short: 'a' }, { name: 'force', short: 'f' }] },

  // ── SSH helpers ──
  { name: 'ssh-add', desc: { en: 'Add keys to the SSH agent', zh_cn: '添加密钥到 SSH agent' }, flags: [{ name: 'list', short: 'l' }, { name: 'delete', short: 'd' }, { name: 'delete-all', short: 'D' }] },
  { name: 'ssh-agent', desc: { en: 'SSH authentication agent', zh_cn: 'SSH 认证代理' } },

  // ── Database backups ──
  { name: 'mysqldump', desc: { en: 'Dump MySQL databases', zh_cn: '导出 MySQL 数据库' }, flags: [{ name: 'user', short: 'u', value: true }, { name: 'password', short: 'p', value: true }, { name: 'host', short: 'h', value: true }, { name: 'port', short: 'P', value: true }, { name: 'databases', value: true }, { name: 'single-transaction' }] },
  { name: 'pg_dump', desc: { en: 'Dump PostgreSQL databases', zh_cn: '导出 PostgreSQL 数据库' }, flags: [{ name: 'username', short: 'U', value: true }, { name: 'host', short: 'h', value: true }, { name: 'format', short: 'F', value: true }, { name: 'file', short: 'f', value: true }, { name: 'schema-only', short: 's' }] },
  { name: 'pg_restore', desc: { en: 'Restore a PostgreSQL dump', zh_cn: '恢复 PostgreSQL 备份' }, flags: [{ name: 'username', short: 'U', value: true }, { name: 'dbname', short: 'd', value: true }, { name: 'jobs', short: 'j', value: true }] },

  // ── Kubernetes ecosystem ──
  { name: 'stern', desc: { en: 'Tail logs from multiple pods', zh_cn: '多 Pod 日志聚合' }, flags: [{ name: 'namespace', short: 'n', value: true }, { name: 'since', short: 's', value: true }, { name: 'selector', short: 'l', value: true }] },
  { name: 'k9s', desc: { en: 'Terminal UI for Kubernetes', zh_cn: 'Kubernetes 终端面板' }, flags: [{ name: 'namespace', short: 'n', value: true }, { name: 'context', value: true }] },

  // ── Modern CLI tools ──
  { name: 'rg', desc: { en: 'Fast recursive search (ripgrep)', zh_cn: '高速递归搜索 ripgrep' }, flags: [{ name: 'ignore-case', short: 'i' }, { name: 'files-with-matches', short: 'l' }, { name: 'word-regexp', short: 'w' }, { name: 'context', short: 'C', value: true }, { name: 'type', short: 't', value: true }] },
  { name: 'fzf', desc: { en: 'Interactive fuzzy finder', zh_cn: '交互式模糊搜索' } },
  { name: 'yq', desc: { en: 'Process YAML like jq', zh_cn: 'YAML 处理工具' }, flags: [{ name: 'in-place', short: 'i' }] },

  // ── Web & services ──
  { name: 'nginx', desc: { en: 'Web server and reverse proxy', zh_cn: 'Web 服务器与反向代理' }, flags: [{ name: 'test-config', short: 't' }, { name: 'signal', short: 's', value: true, desc: { en: 'stop/quit/reload', zh_cn: 'stop/quit/reload' } }, { name: 'config', short: 'c', value: true }] },
  { name: 'certbot', desc: { en: 'Manage TLS certificates (ACME)', zh_cn: 'TLS 证书管理' }, subs: [{ name: 'certonly', desc: { en: 'Obtain a certificate', zh_cn: '申请证书' } }, { name: 'renew', desc: { en: 'Renew certificates', zh_cn: '续期证书' } }], flags: [{ name: 'nginx' }, { name: 'apache' }, { name: 'domain', short: 'd', value: true }, { name: 'dry-run' }] },
  {
    name: 'pm2',
    desc: { en: 'Node.js process manager', zh_cn: 'Node.js 进程管理器' },
    subs: [
      { name: 'start' },
      { name: 'stop' },
      { name: 'restart' },
      { name: 'delete' },
      { name: 'list', desc: { en: 'List processes (ls)', zh_cn: '列出进程（ls）' } },
      { name: 'logs' },
      { name: 'monit', desc: { en: 'Live dashboard', zh_cn: '实时监控面板' } },
      { name: 'startup' },
      { name: 'save' },
    ],
  },
  { name: 'service', desc: { en: 'Run SysV init scripts', zh_cn: '运行 SysV 服务脚本' } },

  // ── More system basics ──
  { name: 'shutdown', desc: { en: 'Schedule a system shutdown', zh_cn: '计划关机' }, flags: [{ name: 'halt', short: 'h' }, { name: 'reboot', short: 'r' }, { name: 'cancel', short: 'c' }] },
  { name: 'reboot', desc: { en: 'Restart the system', zh_cn: '重启系统' } },
  { name: 'poweroff', desc: { en: 'Power off the system', zh_cn: '关机' } },
  { name: 'lsns', desc: { en: 'List namespaces', zh_cn: '列出命名空间' }, flags: [{ name: 'type', short: 't', value: true }] },
  { name: 'gunzip', desc: { en: 'Decompress gzip files', zh_cn: '解压 gzip 文件' }, flags: [{ name: 'keep', short: 'k' }, { name: 'stdout', short: 'c' }] },
  { name: 'more', desc: { en: 'Page through a file', zh_cn: '分页查看' } },
  { name: 'time', desc: { en: 'Measure command runtime', zh_cn: '统计命令耗时' } },
  { name: 'pip3', desc: { en: 'pip for Python 3', zh_cn: 'Python 3 的 pip' } },
  { name: 'javac', desc: { en: 'Java compiler', zh_cn: 'Java 编译器' }, flags: [{ name: 'output-dir', short: 'd', value: true }, { name: 'classpath', short: 'cp', value: true }] },
  { name: 'conda', desc: { en: 'Python environment and package manager', zh_cn: 'Python 环境与包管理' }, subs: [{ name: 'install' }, { name: 'create' }, { name: 'remove' }, { name: 'update' }, { name: 'list' }, { name: 'info' }, { name: 'search' }, { name: 'activate', desc: { en: 'Activate an environment', zh_cn: '激活环境' } }] },
  {
    name: 'vagrant',
    desc: { en: 'VM lifecycle manager', zh_cn: '虚拟机生命周期管理' },
    subs: [
      { name: 'up' },
      { name: 'halt' },
      { name: 'ssh' },
      { name: 'destroy' },
      { name: 'status' },
      { name: 'suspend' },
      { name: 'resume' },
      { name: 'provision' },
    ],
  },
  { name: 'ansible', desc: { en: 'Run ad-hoc automation tasks', zh_cn: '执行临时自动化任务' }, flags: [{ name: 'inventory', short: 'i', value: true }, { name: 'module', short: 'm', value: true }, { name: 'args', short: 'a', value: true }, { name: 'user', short: 'u', value: true }, { name: 'become', short: 'b' }] },
  { name: 'ansible-playbook', desc: { en: 'Run Ansible playbooks', zh_cn: '执行 Ansible 剧本' }, flags: [{ name: 'inventory', short: 'i', value: true }, { name: 'tags', value: true }, { name: 'limit', value: true }, { name: 'check' }, { name: 'become', short: 'b' }] },
]
// Walks the tokens typed so far the way motty's Complete does: the first token
// picks the root command, known flags with values consume the token after
// them, known tokens descend into subcommands, and the first unknown
// non-flag token makes the rest positional — after which a static catalog can
// say nothing. The current word completes into subcommands, or into options
// when it starts with "-".

const rootIndex = new Map<string, BuiltinCommand>()
for (const cmd of builtinCommands) {
  rootIndex.set(cmd.name, cmd)
}

interface TokenizedLine {
  // Completed tokens before the word being typed, without the word itself.
  tokens: string[]
  // The word being typed; '' when the line ends with whitespace.
  word: string
  // The line with the word removed, trailing whitespace collapsed: joining
  // tokens + the completed word reproduces it.
  prefix: string
}

function tokenizeLine(line: string): TokenizedLine | null {
  const trimmed = line.trim()
  if (!trimmed) return null
  const endsWithSpace = /\s$/.test(line)
  const parts = trimmed.split(/\s+/)
  const word = endsWithSpace ? '' : (parts.pop() as string)
  const tokens = parts
  // Rebuild the prefix from the completed tokens so that value + the remaining
  // typed suffix always starts with what is on the line.
  const prefix = tokens.length ? tokens.join(' ') + ' ' : ''
  return { tokens, word, prefix }
}

function findFlag(node: BuiltinCommand, token: string): BuiltinFlag | undefined {
  return node.flags?.find(f => {
    if (token === '--' + f.name) return true
    if (f.short && token === '-' + f.short) return true
    return false
  })
}

// The node the word being typed lives under, plus where the walk stopped.
// null node means the first word is not a known command; positional means
// an argument stopped the walk and nothing can be suggested. argConsumed
// records that the node's first positional slot is taken, so its literal
// arguments are no longer offered (but its options still are).
function resolveNode(tokens: string[]): { node: BuiltinCommand | null; positional: boolean; argConsumed: boolean } {
  const root = rootIndex.get(tokens[0])
  if (!root) return { node: null, positional: false, argConsumed: false }
  let node = root
  let positional = false
  let argConsumed = false
  let expectValue = false
  for (const token of tokens.slice(1)) {
    if (expectValue) {
      expectValue = false
      continue
    }
    if (token === '--') {
      positional = true
      continue
    }
    if (token.startsWith('-') && token.length > 1) {
      const flag = findFlag(node, token)
      if (flag?.value) expectValue = true
      continue
    }
    if (positional) continue
    const child = node.subs?.find(s => s.name === token)
    if (child) {
      node = child
      argConsumed = false
      continue
    }
    if (node.args?.length && !argConsumed) {
      // Declared positional slot: the token takes one, the walk stays on the
      // node and options keep resolving.
      argConsumed = true
      continue
    }
    positional = true
  }
  return { node, positional, argConsumed }
}

function candidatesFromNode(line: TokenizedLine, node: BuiltinCommand, argConsumed: boolean, max: number): BuiltinCandidate[] {
  const { word, prefix, tokens } = line
  const out: BuiltinCandidate[] = []
  // An exactly-typed token is still offered: accepting a row appends the
  // separating space, which is what drops the user onto the next level of
  // the command tree, so "tar" keeps its own row (with its description)
  // instead of vanishing the moment it is fully typed.
  const push = (token: string, desc: LocalizedText | undefined, kind: BuiltinCandidate['kind']) => {
    if (out.length >= max) return
    if (!token.startsWith(word)) return
    out.push({ token, full: prefix + token, matchLength: word.length, desc, kind })
  }

  if (word.startsWith('-')) {
    if (word.length > 2 && !word.startsWith('--')) return []
    // Options typed so far; non-repeatable ones are not offered again.
    const used = new Set<string>()
    for (const token of tokens) {
      if (!token.startsWith('-') || token.length < 2) continue
      used.add(token)
    }
    const flags = node.flags ?? []
    for (const f of flags) {
      if (f.short && used.has('-' + f.short)) continue
      push('--' + f.name, f.desc, 'flag')
      // A lone "-" lists short forms too.
      if (word === '-' && f.short) push('-' + f.short, f.desc, 'flag')
    }
    return out
  }

  for (const sub of node.subs ?? []) {
    push(sub.name, sub.desc, 'subcommand')
  }
  // Literal positional arguments, before the first one is committed.
  if (!argConsumed) {
    for (const arg of node.args ?? []) {
      push(arg.text, arg.desc, 'argument')
    }
  }
  // The word after a space starts a new unit: options remain reachable there
  // the way motty lists children and long flags together, so "tar " offers
  // the -c/-x/-z flags without needing a dash typed first.
  if (word === '') {
    for (const f of node.flags ?? []) {
      push('--' + f.name, f.desc, 'flag')
    }
  }
  return out
}

// Commands that usually sit on the consuming end of a pipe. When the word
// after "|" is empty they lead the list instead of the alphabetical top.
const PIPE_PREFERRED = [
  'grep', 'awk', 'sed', 'sort', 'head', 'tail', 'wc', 'cut', 'uniq',
  'xargs', 'less', 'jq', 'tee',
]

// The last pipeline operator starts a fresh command line: everything after
// "|", ";" or "&&" completes on its own, while the accepted value keeps what
// came before it. motty refuses pipes outright (quotes and expansions make
// them unprovable); uniTerm completes the plain last segment, which covers
// the everyday "ps aux | " case without pretending to parse a shell.
function splitPipeline(line: string): { head: string; tail: string } | null {
  let idx = -1
  for (let i = 0; i < line.length; i++) {
    const c = line[i]
    if (c === '|' || c === ';') idx = i
    else if (c === '&' && line[i + 1] === '&') {
      idx = i + 1
      i++
    }
  }
  if (idx < 0) return null
  return { head: line.slice(0, idx + 1), tail: line.slice(idx + 1) }
}

export function completeBuiltin(line: string, max: number = MAX_CANDIDATES): BuiltinCandidate[] {
  // Complete the last segment of a pipeline.
  const seg = splitPipeline(line)
  const head = seg?.head ?? ''
  const tail = seg ? seg.tail : line
  let tokenized = tokenizeLine(tail)
  if (!tokenized) {
    // An empty segment only makes sense after an operator: "ps aux | " is a
    // fresh command line, a bare empty line is not.
    if (!seg || tail.trim() !== '') return []
    tokenized = { tokens: [], word: '', prefix: '' }
  }
  const tokens = tokenized.tokens
  const word = tokenized.word
  // The accepted value must reproduce the whole line, operator and the
  // spacing after it included ("ps aux | sort", not "ps aux |sort").
  const leadWs = tail.slice(0, tail.length - tail.trimStart().length)
  const fullLine: TokenizedLine = { tokens, word, prefix: head + leadWs + tokenized.prefix }

  // First word: complete into command names.
  if (tokens.length === 0) {
    const out: BuiltinCandidate[] = []
    if (head && word === '') {
      // Right after a pipe the user is picking a consumer: lead with the
      // commands that usually take piped input, then the rest.
      const preferred = new Set(PIPE_PREFERRED)
      for (const name of PIPE_PREFERRED) {
        const cmd = rootIndex.get(name)
        if (cmd && out.length < max) {
          out.push({ token: cmd.name, full: fullLine.prefix + cmd.name, matchLength: 0, desc: cmd.desc, kind: 'command' })
        }
      }
      for (const cmd of builtinCommands) {
        if (out.length >= max) break
        if (preferred.has(cmd.name)) continue
        out.push({ token: cmd.name, full: fullLine.prefix + cmd.name, matchLength: 0, desc: cmd.desc, kind: 'command' })
      }
      return out
    }
    for (const cmd of builtinCommands) {
      if (out.length >= max) break
      if (!cmd.name.startsWith(word)) continue
      out.push({ token: cmd.name, full: fullLine.prefix + cmd.name, matchLength: word.length, desc: cmd.desc, kind: 'command' })
    }
    return out
  }

  const { node, positional, argConsumed } = resolveNode(tokens)
  if (!node || positional) return []
  return candidatesFromNode(fullLine, node, argConsumed, max)
}

export function getLocalizedText(text: LocalizedText | undefined, locale: string): string | undefined {
  if (!text) return undefined
  // Simplified Chinese only: the catalog is authored in zh-CN, and showing it
  // to zh-TW users would mix scripts. Everything else reads English.
  if (locale === 'zh-CN') return text.zh_cn
  return text.en
}

