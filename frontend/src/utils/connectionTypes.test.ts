// Regression tests for the connection-type registry lookups: every entry
// resolves an icon, label and color, the group (directory) entry exposes the
// closed/open folder pair, and the string-based lookup used by TabItem stays
// type-correct (a bare string must not be treated as a {type} object).
import { describe, it, expect } from 'vitest'
import { CONNECTION_TYPES, connectionTypeInfo, connectionTypeIcon, connectionTypeIconOfKind, connectionTypeLabel, connectionTypeColorOfKind, connectionGroupIcon, connectionGroupColor, resolveGroupIcon, connectionDisplayIcon, connectionDisplayColor, connectionBrandColor, localShellMarkId, setJDBCPluginLabels, brandIcon } from './connectionTypes'
import { iconColorValue } from './iconPalette'
import { customIconComponent } from './iconCatalog'

import BrandAnolis from '../components/icons/brand/BrandAnolis.vue'
import BrandApachedoris from '../components/icons/brand/BrandApachedoris.vue'
import BrandBash from '../components/icons/brand/BrandBash.vue'
import BrandFish from '../components/icons/brand/BrandFish.vue'
import BrandGitbash from '../components/icons/brand/BrandGitbash.vue'
import BrandPowershell from '../components/icons/brand/BrandPowershell.vue'
import BrandClickhouse from '../components/icons/brand/BrandClickhouse.vue'
import BrandOracle from '../components/icons/brand/BrandOracle.vue'
import BrandCloudberry from '../components/icons/brand/BrandCloudberry.vue'
import BrandCockroachdb from '../components/icons/brand/BrandCockroachdb.vue'
import BrandContainerd from '../components/icons/brand/BrandContainerd.vue'
import BrandDameng from '../components/icons/brand/BrandDameng.vue'
import BrandDocker from '../components/icons/brand/BrandDocker.vue'
import BrandGbase from '../components/icons/brand/BrandGbase.vue'
import BrandGoldendb from '../components/icons/brand/BrandGoldendb.vue'
import BrandGreatsql from '../components/icons/brand/BrandGreatsql.vue'
import BrandGreenplum from '../components/icons/brand/BrandGreenplum.vue'
import BrandHighgo from '../components/icons/brand/BrandHighgo.vue'
import BrandKingbase from '../components/icons/brand/BrandKingbase.vue'
import BrandKubernetes from '../components/icons/brand/BrandKubernetes.vue'
import BrandKylinos from '../components/icons/brand/BrandKylinos.vue'
import BrandLinux from '../components/icons/brand/BrandLinux.vue'
import BrandMysql from '../components/icons/brand/BrandMysql.vue'
import BrandNeokylin from '../components/icons/brand/BrandNeokylin.vue'
import BrandNfsdesktop from '../components/icons/brand/BrandNfsdesktop.vue'
import BrandOpengauss from '../components/icons/brand/BrandOpengauss.vue'
import BrandOpensearch from '../components/icons/brand/BrandOpensearch.vue'
import BrandPodman from '../components/icons/brand/BrandPodman.vue'
import BrandPostgresql from '../components/icons/brand/BrandPostgresql.vue'
import BrandRedis from '../components/icons/brand/BrandRedis.vue'
import BrandRqlite from '../components/icons/brand/BrandRqlite.vue'
import BrandSqlserver from '../components/icons/brand/BrandSqlserver.vue'
import BrandStarrocks from '../components/icons/brand/BrandStarrocks.vue'
import BrandUos from '../components/icons/brand/BrandUos.vue'
import BrandUbuntu from '../components/icons/brand/BrandUbuntu.vue'
import BrandValkey from '../components/icons/brand/BrandValkey.vue'
import BrandVastbase from '../components/icons/brand/BrandVastbase.vue'
import BrandWindows11 from '../components/icons/brand/BrandWindows11.vue'
import BrandYugabytedb from '../components/icons/brand/BrandYugabytedb.vue'
import BrandClearlinux from '../components/icons/brand/BrandClearlinux.vue'
import BrandCtyunos from '../components/icons/brand/BrandCtyunos.vue'
import BrandDragonflybsd from '../components/icons/brand/BrandDragonflybsd.vue'
import BrandElementary from '../components/icons/brand/BrandElementary.vue'
import BrandGentoo from '../components/icons/brand/BrandGentoo.vue'
import BrandKylinsec from '../components/icons/brand/BrandKylinsec.vue'
import BrandLinuxmint from '../components/icons/brand/BrandLinuxmint.vue'
import BrandLinxos from '../components/icons/brand/BrandLinxos.vue'
import BrandInspur from '../components/icons/brand/BrandInspur.vue'
import BrandManjaro from '../components/icons/brand/BrandManjaro.vue'
import BrandNetbsd from '../components/icons/brand/BrandNetbsd.vue'
import BrandNewstart from '../components/icons/brand/BrandNewstart.vue'
import BrandNixos from '../components/icons/brand/BrandNixos.vue'
import BrandOpenbsd from '../components/icons/brand/BrandOpenbsd.vue'
import BrandOpencloudos from '../components/icons/brand/BrandOpencloudos.vue'
import BrandOpeneuler from '../components/icons/brand/BrandOpeneuler.vue'
import BrandPhoton from '../components/icons/brand/BrandPhoton.vue'
import BrandPopos from '../components/icons/brand/BrandPopos.vue'
import BrandRedflag from '../components/icons/brand/BrandRedflag.vue'
import BrandRuijie from '../components/icons/brand/BrandRuijie.vue'
import BrandSlackware from '../components/icons/brand/BrandSlackware.vue'
import BrandSolaris from '../components/icons/brand/BrandSolaris.vue'
import BrandTencentos from '../components/icons/brand/BrandTencentos.vue'
import BrandVoidlinux from '../components/icons/brand/BrandVoidlinux.vue'
import { Boxes, Database } from '@lucide/vue'

describe('connectionTypes registry', () => {
  it('gives every entry an icon and label', () => {
    for (const info of CONNECTION_TYPES) {
      expect(info.icon, info.type).toBeTruthy()
      expect(info.label, info.type).toBeTruthy()
      expect(connectionTypeInfo(info.type), info.type).toBeTruthy()
      expect(connectionTypeIconOfKind(info.type), info.type).toBeTruthy()
    }
  })

  it('resolves icons from config objects and bare type strings', () => {
    expect(connectionTypeIcon({ type: 'ssh' })).toBeTruthy()
    // standalone nosql types expose their brand mark directly
    expect(connectionTypeInfo('valkey')!.icon).toBe(BrandValkey)
    expect(connectionTypeInfo('redis')!.icon).toBeTruthy()
    expect(connectionTypeIcon(null)).toBeUndefined()
    // the object helper must not silently resolve for a bare string
    expect(connectionTypeIcon('ssh' as never)).toBeUndefined()
  })

  it('labels filter keys for discriminated subtypes', () => {
    expect(connectionTypeLabel('database:mysql')).toBe('MySQL')
    expect(connectionTypeLabel('container:docker')).toBe('Docker')
    expect(connectionTypeLabel('redis')).toBe('Redis')
  })

  it('resolves icon colors from dedicated per-category variables', () => {
    expect(connectionTypeColorOfKind('ssh')).toBe('var(--cat-terminal)')
    expect(connectionTypeColorOfKind('sftp')).toBe('var(--cat-filetransfer)')
    expect(connectionTypeColorOfKind('database')).toBe('var(--cat-sql)')
    expect(connectionTypeColorOfKind('redis')).toBe('var(--cat-nosql)')
    expect(connectionTypeColorOfKind('k8s')).toBe('var(--cat-container)')
    expect(connectionTypeColorOfKind('group')).toBe('var(--cat-group)')
    expect(connectionTypeColorOfKind('nonexistent')).toBeUndefined()
  })

  it('exposes the closed/open folder pair for groups', () => {
    const info = connectionTypeInfo('group')!
    expect(info.icon).toBeTruthy()
    expect(info.iconOpen).toBeTruthy()
    expect(connectionGroupIcon(false)).toBe(info.icon)
    expect(connectionGroupIcon(true)).toBe(info.iconOpen)
  })

  it('exposes database brand icons directly on the registry icon field', () => {
    const iconOf = (type: string, dbType?: string) =>
      CONNECTION_TYPES.find(t => t.type === type && t.dbType === dbType)!.icon
    expect(iconOf('database', 'mysql')).toBe(BrandMysql)
    expect(iconOf('database', 'postgres')).toBe(BrandPostgresql)
    expect(iconOf('database', 'rqlite')).toBe(BrandRqlite)
    expect(iconOf('database', 'sqlserver')).toBe(BrandSqlserver)
    expect(connectionTypeInfo('redis')!.icon).toBe(BrandRedis)
    expect(connectionTypeInfo('opensearch')!.icon).toBe(BrandOpensearch)
    // marks traced from the vendors' own site icons
    expect(iconOf('database', 'dm')).toBe(BrandDameng)
    expect(iconOf('database', 'opengauss')).toBe(BrandOpengauss)
    expect(iconOf('database', 'greenplum')).toBe(BrandGreenplum)
    expect(iconOf('database', 'greatsql')).toBe(BrandGreatsql)
    expect(iconOf('database', 'highgo')).toBe(BrandHighgo)
    expect(iconOf('database', 'vastbase')).toBe(BrandVastbase)
    expect(iconOf('database', 'cloudberry')).toBe(BrandCloudberry)
    expect(iconOf('database', 'cockroachdb')).toBe(BrandCockroachdb)
    expect(iconOf('database', 'yugabytedb')).toBe(BrandYugabytedb)
    expect(iconOf('database', 'kingbase')).toBe(BrandKingbase)
    expect(iconOf('database', 'goldendb')).toBe(BrandGoldendb)
    expect(iconOf('database', 'starrocks')).toBe(BrandStarrocks)
    expect(CONNECTION_TYPES.find(t => t.dbType === 'doris')!.icon).toBe(BrandApachedoris)
    // the three GBase editions share one brand mark
    expect(iconOf('database', 'gbase8a')).toBe(BrandGbase)
    expect(iconOf('database', 'gbase8c')).toBe(BrandGbase)
    expect(iconOf('database', 'gbase8s')).toBe(BrandGbase)
  })

  it('exposes container brand icons per runtime on the registry icon field', () => {
    const iconOf = (runtime?: string) =>
      CONNECTION_TYPES.find(t => t.type === 'container' && t.containerRuntime === runtime)!.icon
    expect(iconOf('docker')).toBe(BrandDocker)
    expect(iconOf('podman')).toBe(BrandPodman)
    expect(iconOf('nerdctl')).toBe(BrandContainerd)
    expect(connectionTypeInfo('k8s')!.icon).toBe(BrandKubernetes)
    // wslc has no brand asset — and must not pick up docker's
    expect(iconOf('wslc')).toBe(Boxes)
  })

  it('resolves config icons by dbType/containerRuntime, not the base type', () => {
    // the first 'database'/'container' registry entries must not win for
    // other subtypes of the same base type
    expect(connectionTypeIcon({ type: 'database', dbType: 'oracle' })).toBe(BrandOracle)
    expect(connectionTypeIcon({ type: 'database', dbType: 'postgres' })).toBe(BrandPostgresql)
    expect(connectionTypeIcon({ type: 'database', dbType: 'clickhouse' })).toBe(BrandClickhouse)
    // dynamic JDBC plugin dbTypes render the plain Database glyph
    expect(connectionTypeIcon({ type: 'database', dbType: 'jdbc_x' })).toBe(Database)
    expect(connectionTypeIcon({ type: 'container', containerRuntime: 'podman' })).toBe(BrandPodman)
    expect(connectionTypeIcon({ type: 'container', containerRuntime: 'wslc' })).toBe(Boxes)
    // an empty dbType (the form's default) must not mask containerRuntime
    expect(connectionTypeIcon({ type: 'container', dbType: '', containerRuntime: 'podman' })).toBe(BrandPodman)
    expect(connectionTypeIcon({ type: 'container', dbType: '', containerRuntime: 'nerdctl' })).toBe(BrandContainerd)
    // missing/unknown discriminator falls back to the base type's first entry
    expect(connectionTypeIcon({ type: 'database' })).toBe(BrandMysql)
    expect(connectionTypeIcon({ type: 'database', dbType: 'nosuchdb' })).toBe(BrandMysql)
    // the display resolver honors the same discriminator
    expect(connectionDisplayIcon({ type: 'database', dbType: 'oracle' })).toBe(BrandOracle)
    expect(connectionDisplayIcon({ type: 'container', containerRuntime: 'podman' })).toBe(BrandPodman)
  })

  it('resolves the SSH display icon from the detected distro id', () => {
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'windows' })).toBe(BrandWindows11)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'ubuntu' })).toBe(BrandUbuntu)
    // Kylin family + Anolis use the marks traced from vendor brand imagery
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'kylin' })).toBe(BrandKylinos)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'neokylin' })).toBe(BrandNeokylin)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'anolis' })).toBe(BrandAnolis)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'uos' })).toBe(BrandUos)
    // distros without their own mark use the generic Linux mark
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'amazon' })).toBe(BrandLinux)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'nfsdesktop' })).toBe(BrandNfsdesktop)
    // newly added OS/distro/vendor marks
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'ruijie' })).toBe(BrandRuijie)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'opencloudos' })).toBe(BrandOpencloudos)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'tencentos' })).toBe(BrandTencentos)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'kylinsec' })).toBe(BrandKylinsec)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'ctyunos' })).toBe(BrandCtyunos)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'clearlinux' })).toBe(BrandClearlinux)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'linuxmint' })).toBe(BrandLinuxmint)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'popos' })).toBe(BrandPopos)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'elementary' })).toBe(BrandElementary)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'manjaro' })).toBe(BrandManjaro)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'gentoo' })).toBe(BrandGentoo)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'nixos' })).toBe(BrandNixos)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'voidlinux' })).toBe(BrandVoidlinux)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'slackware' })).toBe(BrandSlackware)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'photon' })).toBe(BrandPhoton)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'openbsd' })).toBe(BrandOpenbsd)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'netbsd' })).toBe(BrandNetbsd)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'dragonflybsd' })).toBe(BrandDragonflybsd)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'solaris' })).toBe(BrandSolaris)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'redflag' })).toBe(BrandRedflag)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'newstart' })).toBe(BrandNewstart)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'linxos' })).toBe(BrandLinxos)
    // EulerOS and Huawei Cloud EulerOS share the openEuler mark
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'euleros' })).toBe(BrandOpeneuler)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'hce' })).toBe(BrandOpeneuler)
    // detected distros without a standalone mark fall back to the default SSH icon
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'keyarchos' })).toBe(connectionTypeInfo('ssh')!.icon)
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'loongnix' })).toBe(connectionTypeInfo('ssh')!.icon)
    // live distro wins over the persisted value
    expect(connectionDisplayIcon({ type: 'ssh', detectedOS: 'ubuntu' }, 'windows')).toBe(BrandWindows11)
    // unknown distro / non-ssh types keep the registry icon
    expect(connectionDisplayIcon({ type: 'ssh' })).toBe(connectionTypeInfo('ssh')!.icon)
    expect(connectionDisplayIcon({ type: 'telnet', detectedOS: 'ubuntu' })).toBe(connectionTypeInfo('telnet')!.icon)
  })

  it('resolves auto brand colors from the standard palette with live detection taking precedence', () => {
    const ubuntu = { type: 'ssh', detectedOS: 'ubuntu' }
    expect(connectionBrandColor(ubuntu)).toBe(iconColorValue('orange'))
    expect(connectionBrandColor(ubuntu, 'rocky')).toBe(iconColorValue('green'))
    expect(connectionBrandColor(ubuntu, 'unknown')).toBeUndefined()
    expect(connectionBrandColor({ type: 'ssh' })).toBeUndefined()
    expect(connectionBrandColor({ type: 'telnet', detectedOS: 'ubuntu' })).toBeUndefined()
    // databases, containers, local shells and WSL distros use their brand color
    expect(connectionDisplayColor({ type: 'database', dbType: 'mysql' })).toBe(iconColorValue('cyan'))
    expect(connectionDisplayColor({ type: 'database', dbType: 'mariadb' })).toBe(iconColorValue('brown'))
    expect(connectionDisplayColor({ type: 'container', containerRuntime: 'docker' })).toBe(iconColorValue('blue'))
    expect(connectionDisplayColor({ type: 'local', shellPath: 'C:/Program Files/PowerShell/7/pwsh.exe' })).toBe(iconColorValue('blue'))
    expect(connectionDisplayColor({ type: 'wsl', shellPath: 'wsl://Ubuntu' })).toBe(iconColorValue('orange'))
    // no brand match falls back to the category color
    expect(connectionDisplayColor({ type: 'ssh' })).toBe('var(--cat-terminal)')
    // custom color overrides auto detection; unknown keys fall back to auto
    expect(connectionDisplayColor({ ...ubuntu, customIconColor: 'purple' })).toBe(iconColorValue('purple'))
    expect(connectionDisplayColor({ ...ubuntu, customIconColor: 'not-a-color' })).toBe(iconColorValue('orange'))
  })

  it('resolves hand-picked brand icons to their official color when icon color is auto', () => {
    // matching auto-detection: brand:huawei → red (same as OS_BRAND_COLORS)
    expect(connectionBrandColor({ type: 'ssh', customIcon: 'brand:huawei' })).toBe(iconColorValue('red'))
    // Qianxin brand yellow; Sangfor and Inspur blue
    expect(connectionBrandColor({ type: 'ssh', customIcon: 'brand:qianxin' })).toBe(iconColorValue('yellow'))
    expect(connectionBrandColor({ type: 'ssh', customIcon: 'brand:sangfor' })).toBe(iconColorValue('blue'))
    expect(connectionBrandColor({ type: 'ssh', customIcon: 'brand:inspur' })).toBe(iconColorValue('blue'))
    expect(connectionBrandColor({ type: 'ssh', detectedOS: 'inspur' })).toBe(iconColorValue('blue'))
    // explicit icon color still wins over the brand's official color
    expect(connectionBrandColor({ type: 'ssh', customIcon: 'brand:huawei', customIconColor: 'purple' })).toBe(iconColorValue('purple'))
    // unknown brand falls through the brand lookup to the type branch
    expect(connectionBrandColor({ type: 'database', customIcon: 'brand:missing', dbType: 'mysql' })).toBe(iconColorValue('cyan'))
    // bare type (no customIcon) stays undefined → category-color fallback
    expect(connectionBrandColor({ type: 'ssh' })).toBeUndefined()
  })

  it('applies custom icon overrides before automatic resolution', () => {
    const ubuntu = { type: 'ssh', detectedOS: 'ubuntu' }
    expect(connectionDisplayIcon({ ...ubuntu, customIcon: 'lucide:database' })).toBe(customIconComponent('lucide:database'))
    expect(connectionDisplayIcon({ ...ubuntu, customIcon: 'brand:mysql' })).toBe(BrandMysql)
    // unknown custom key falls back to the automatic icon
    expect(connectionDisplayIcon({ ...ubuntu, customIcon: 'brand:missing' })).toBe(BrandUbuntu)
    // custom icon also works for local shells and group types
    expect(connectionDisplayIcon({ type: 'local', shellPath: 'C:/Program Files/PowerShell/7/pwsh.exe', customIcon: 'brand:ubuntu' })).toBe(BrandUbuntu)
  })

  it('resolves group custom icon and color with folder fallback', () => {
    expect(resolveGroupIcon({}, false)).toBe(connectionTypeInfo('group')!.icon)
    expect(resolveGroupIcon({}, true)).toBe(connectionTypeInfo('group')!.iconOpen)
    const custom = customIconComponent('lucide:server')
    expect(custom).toBeTruthy()
    expect(resolveGroupIcon({ icon: 'lucide:server' }, false)).toBe(custom)
    // custom icon stays the same while expanded
    expect(resolveGroupIcon({ icon: 'lucide:server' }, true)).toBe(custom)
    expect(connectionGroupColor('brown')).toBe(iconColorValue('brown'))
    expect(connectionGroupColor('nope')).toBe('var(--cat-group)')
    expect(connectionGroupColor(undefined)).toBe('var(--cat-group)')
  })

  it('resolves the local-shell mark from the launched shell, no detection', () => {
    // dedicated shell marks
    expect(localShellMarkId('C:/Program Files/PowerShell/7/pwsh.exe', 'windows')).toBe('powershell')
    expect(localShellMarkId('C:/Program Files/Git/bin/bash.exe', 'windows')).toBe('gitbash')
    expect(localShellMarkId('C:/ProgramData/chocolatey/bin/bash.exe', 'windows')).toBe('gitbash')
    expect(localShellMarkId('C:/cygwin64/bin/bash.exe', 'windows')).toBe('bash')
    expect(localShellMarkId('/usr/bin/zsh', 'darwin')).toBe('zsh')
    expect(localShellMarkId('/usr/bin/fish', 'darwin')).toBe('fish')
    expect(localShellMarkId('C:/tools/fish.exe', 'windows')).toBe('fish')
    // CMD/Clink keep the registry icon
    expect(localShellMarkId('C:/Windows/System32/cmd.exe', 'windows')).toBeNull()
    expect(localShellMarkId('clink://C:/clink/cmd.exe', 'windows')).toBeNull()
    expect(localShellMarkId('admin://C:/Windows/System32/cmd.exe', 'windows')).toBeNull()
    // unrecognized shells keep the registry icon
    expect(localShellMarkId('C:/tools/nu.exe', 'windows')).toBeNull()
    expect(localShellMarkId(undefined, 'windows')).toBeNull()
    expect(localShellMarkId(undefined, 'android')).toBeNull()
    // WSL resolves its distro's OS mark, versioned names included
    expect(localShellMarkId('wsl://Ubuntu-22.04', 'windows')).toBe('ubuntu')
    expect(localShellMarkId('wsl://Debian', 'windows')).toBe('debian')
    expect(localShellMarkId('wsl://NotADistro', 'windows')).toBe('linux')
    expect(localShellMarkId('wsl://', 'windows')).toBe('linux')
    // the display resolver wiring
    expect(connectionDisplayIcon({ type: 'local', shellPath: 'C:/Program Files/PowerShell/7/pwsh.exe' })).toBe(BrandPowershell)
    expect(connectionDisplayIcon({ type: 'local', shellPath: 'C:/Program Files/Git/bin/bash.exe' })).toBe(BrandGitbash)
    expect(connectionDisplayIcon({ type: 'local', shellPath: 'C:/cygwin64/bin/bash.exe' })).toBe(BrandBash)
    expect(connectionDisplayIcon({ type: 'local', shellPath: '/usr/bin/fish' })).toBe(BrandFish)
    expect(connectionDisplayIcon({ type: 'wsl', shellPath: 'wsl://Ubuntu' })).toBe(BrandUbuntu)
    // unrecognized local shell keeps the registry Lucide icon
    expect(connectionDisplayIcon({ type: 'local', shellPath: 'C:/tools/nu.exe' })).toBe(connectionTypeInfo('local')!.icon)
    expect(connectionDisplayIcon({ type: 'local-file' })).toBe(connectionTypeInfo('local-file')!.icon)
  })

  it('resolves JDBC plugin brand icons and falls back to the generic glyph', () => {
    setJDBCPluginLabels([
      { dbType: 'jdbc_hive', name: 'Apache Hive', icon: '' },
      { dbType: 'jdbc_mysql', name: 'MySQL', icon: 'mysql' },
      { dbType: 'jdbc_unknown', name: 'Mystery', icon: 'not-a-brand' },
    ])
    expect(brandIcon('mysql')).toBe(BrandMysql)
    expect(brandIcon('not-a-brand')).toBeUndefined()
    expect(brandIcon('')).toBeUndefined()
    expect(connectionTypeIcon({ type: 'database', dbType: 'jdbc_hive' })).toBe(Database)
    expect(connectionTypeIcon({ type: 'database', dbType: 'jdbc_mysql' })).toBe(BrandMysql)
    expect(connectionTypeIcon({ type: 'database', dbType: 'jdbc_unknown' })).toBe(Database)
    expect(connectionDisplayIcon({ type: 'database', dbType: 'jdbc_mysql' })).toBe(BrandMysql)
    expect(connectionTypeLabel('database:jdbc_mysql')).toBe('MySQL')
    setJDBCPluginLabels([])
  })
})
