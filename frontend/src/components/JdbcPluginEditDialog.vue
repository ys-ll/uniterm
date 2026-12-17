<template>
  <el-dialog
    append-to-body
    :model-value="visible"
    :title="editing ? t('settings.jdbcEditPlugin') : t('settings.jdbcAddPlugin')"
    width="31.25rem"
    @update:model-value="(v: boolean) => emit('update:visible', v)"
  >
    <el-form label-width="5.625rem">
      <el-form-item :label="t('settings.jdbcTemplate')">
        <el-select
          v-model="selectedTemplate"
          clearable
          filterable
          style="width: 100%"
          :placeholder="t('settings.jdbcTemplatePlaceholder')"
          @change="applyTemplate"
        >
          <el-option v-for="tpl in templates" :key="tpl.name" :value="tpl.name" :label="tpl.name" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('settings.jdbcIcon')">
        <el-select
          v-model="form.icon"
          clearable
          filterable
          style="width: 100%"
          :placeholder="t('settings.jdbcIconPlaceholder')"
        >
          <template #label="{ label, value }">
            <span v-if="value && BRAND_ICON_BY_KEY[value]" class="icon-option">
              <el-icon><component :is="BRAND_ICON_BY_KEY[value]" /></el-icon>
              {{ label }}
            </span>
            <span v-else>{{ label }}</span>
          </template>
          <el-option v-for="opt in BRAND_ICON_OPTIONS" :key="opt.key" :value="opt.key" :label="opt.label">
            <span class="icon-option">
              <el-icon><component :is="BRAND_ICON_BY_KEY[opt.key]" /></el-icon>
              {{ opt.label }}
            </span>
          </el-option>
        </el-select>
      </el-form-item>
      <el-form-item :label="t('settings.jdbcPluginName')" required>
        <el-input v-model="form.name" :placeholder="t('settings.jdbcPluginNamePlaceholder')" />
      </el-form-item>
      <el-form-item :label="t('settings.jdbcJar')" required>
        <el-select v-model="jarFile" filterable style="width: 100%" @change="onJarChange">
          <el-option v-for="j in jars" :key="j.file" :value="j.file" :label="j.file" />
        </el-select>
        <div v-if="jarFile" class="field-hint">{{ driverHint }}</div>
      </el-form-item>
      <el-form-item :label="t('settings.jdbcDriverClass')" required>
        <el-input v-model="form.driverClass" :placeholder="driverPlaceholder" />
      </el-form-item>
      <el-form-item :label="t('settings.jdbcUrlTemplate')" required>
        <el-input v-model="form.urlTemplate" :placeholder="t('settings.jdbcUrlTemplatePlaceholder')" />
        <div class="field-hint">{{ t('settings.jdbcUrlTemplateHint') }}</div>
      </el-form-item>
      <el-form-item :label="t('settings.jdbcDialect')" required>
        <el-select v-model="form.dialect" style="width: 100%">
          <el-option v-for="d in dialects" :key="d" :value="d" :label="d" />
        </el-select>
        <div class="field-hint">{{ t('settings.jdbcDialectHint') }}</div>
      </el-form-item>
      <el-form-item :label="t('settings.jdbcDefaultPort')">
        <el-input-number v-model="form.defaultPort" :min="0" :max="65535" controls-position="right" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="emit('update:visible', false)">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" @click="save">{{ t('common.save') }}</el-button>
    </template>
  </el-dialog>
</template>

<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from '../i18n'
import { ElMessage } from 'element-plus'
import { JdbcSavePlugin } from '../../bindings/github.com/ys-ll/uniterm/app'
import { BRAND_ICON_BY_KEY, BRAND_ICON_OPTIONS } from '../utils/connectionTypes'

// Local shapes of the backend scan results and plugin config (the generated
// bindings models are JS-only, so re-declare them for the type checker).
interface JdbcDriverJar { file: string; path: string; size: number; classes: string[]; error?: string }
interface JdbcPluginConfig {
  dbType: string
  name: string
  jar: string
  driverClass: string
  urlTemplate: string
  dialect: string
  icon?: string
  defaultPort?: number
}

const props = defineProps<{ visible: boolean; plugin: JdbcPluginConfig | null; jars: JdbcDriverJar[]; existingDbTypes?: string[] }>()
const emit = defineEmits<{ (e: 'update:visible', v: boolean): void; (e: 'saved'): void }>()
const { t } = useI18n()

const dialects = ['sqlite', 'mysql', 'postgres', 'sqlserver', 'oracle', 'dm', 'informix', 'clickhouse', 'db2', 'trino', 'hive', 'sybase']

// Built-in templates for common JDBC-only databases. Fields prefill the form;
// every value stays editable (dialect presets are best-effort matches for the
// family — browsing may need a different preset for exotic catalogs).
interface JdbcTemplate {
  name: string
  driverClass: string
  urlTemplate: string
  dialect: string
  icon?: string
  defaultPort?: number
}

const templates: JdbcTemplate[] = [
  { name: 'Amazon Redshift', driverClass: 'com.amazon.redshift.jdbc.Driver', urlTemplate: 'jdbc:redshift://{host}:{port}/{db}', dialect: 'postgres', icon: 'redshift', defaultPort: 5439 },
  { name: 'Apache Hive', driverClass: 'org.apache.hive.jdbc.HiveDriver', urlTemplate: 'jdbc:hive2://{host}:{port}/{db}', dialect: 'hive', icon: 'hive', defaultPort: 10000 },
  { name: 'Apache Impala', driverClass: 'com.cloudera.impala.jdbc.Driver', urlTemplate: 'jdbc:impala://{host}:{port}/{db}', dialect: 'hive', icon: 'impala', defaultPort: 21050 },
  { name: 'ClickHouse', driverClass: 'com.clickhouse.jdbc.ClickHouseDriver', urlTemplate: 'jdbc:clickhouse://{host}:{port}/{db}', dialect: 'clickhouse', icon: 'clickhouse', defaultPort: 8123 },
  { name: 'Cloudberry', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'cloudberry', defaultPort: 5432 },
  { name: 'CockroachDB', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'cockroachdb', defaultPort: 26257 },
  { name: 'Derby', driverClass: 'org.apache.derby.jdbc.ClientDriver', urlTemplate: 'jdbc:derby://{host}:{port}/{db}', dialect: 'postgres', icon: 'derby', defaultPort: 1527 },
  { name: 'DM (Dameng)', driverClass: 'dm.jdbc.driver.DmDriver', urlTemplate: 'jdbc:dm://{host}:{port}', dialect: 'dm', icon: 'dm', defaultPort: 5236 },
  { name: 'Doris', driverClass: 'com.mysql.cj.jdbc.Driver', urlTemplate: 'jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true', dialect: 'mysql', icon: 'doris', defaultPort: 9030 },
  { name: 'Firebird', driverClass: 'org.firebirdsql.jdbc.FBDriver', urlTemplate: 'jdbc:firebirdsql://{host}:{port}/{db}', dialect: 'postgres', icon: 'firebird', defaultPort: 3050 },
  { name: 'GBase 8a', driverClass: 'com.gbase.jdbc.Driver', urlTemplate: 'jdbc:gbase://{host}:{port}/{db}', dialect: 'mysql', icon: 'gbase', defaultPort: 5258 },
  { name: 'GBase 8c', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'gbase', defaultPort: 5432 },
  { name: 'GBase 8s', driverClass: 'com.gbasedbt.jdbc.Driver', urlTemplate: 'jdbc:gbasedbt-sqli://{host}:{port}/{db}:DELIMIDENT=y', dialect: 'informix', icon: 'gbase' },
  { name: 'GoldenDB', driverClass: 'com.mysql.cj.jdbc.Driver', urlTemplate: 'jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true', dialect: 'mysql', icon: 'goldendb', defaultPort: 3306 },
  { name: 'GreatSQL', driverClass: 'com.mysql.cj.jdbc.Driver', urlTemplate: 'jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true', dialect: 'mysql', icon: 'greatsql', defaultPort: 3306 },
  { name: 'Greenplum', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'greenplum', defaultPort: 5432 },
  { name: 'H2', driverClass: 'org.h2.Driver', urlTemplate: 'jdbc:h2:tcp://{host}:{port}/{db}', dialect: 'postgres', icon: 'h2' },
  { name: 'HighGo', driverClass: 'com.highgo.jdbc.Driver', urlTemplate: 'jdbc:highgo://{host}:{port}/{db}', dialect: 'postgres', icon: 'highgo', defaultPort: 5866 },
  { name: 'HSQLDB', driverClass: 'org.hsqldb.jdbc.JDBCDriver', urlTemplate: 'jdbc:hsqldb:hsql://{host}:{port}/{db}', dialect: 'postgres', icon: 'hsqldb' },
  { name: 'IBM Db2', driverClass: 'com.ibm.db2.jcc.DB2Driver', urlTemplate: 'jdbc:db2://{host}:{port}/{db}', dialect: 'db2', icon: 'db2', defaultPort: 50000 },
  { name: 'Informix', driverClass: 'com.informix.jdbc.IfxDriver', urlTemplate: 'jdbc:informix-sqli://{host}:{port}/{db}:DELIMIDENT=y', dialect: 'informix', icon: 'informix', defaultPort: 9088 },
  { name: 'KingbaseES', driverClass: 'com.kingbase8.Driver', urlTemplate: 'jdbc:kingbase8://{host}:{port}/{db}', dialect: 'postgres', icon: 'kingbase', defaultPort: 54321 },
  { name: 'MariaDB', driverClass: 'org.mariadb.jdbc.Driver', urlTemplate: 'jdbc:mariadb://{host}:{port}/{db}', dialect: 'mysql', icon: 'mariadb', defaultPort: 3306 },
  { name: 'MySQL', driverClass: 'com.mysql.cj.jdbc.Driver', urlTemplate: 'jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true', dialect: 'mysql', icon: 'mysql', defaultPort: 3306 },
  { name: 'OceanBase', driverClass: 'com.oceanbase.jdbc.Driver', urlTemplate: 'jdbc:oceanbase://{host}:{port}/{db}', dialect: 'mysql', icon: 'oceanbase', defaultPort: 2881 },
  { name: 'openGauss', driverClass: 'org.opengauss.Driver', urlTemplate: 'jdbc:opengauss://{host}:{port}/{db}', dialect: 'postgres', icon: 'opengauss', defaultPort: 5432 },
  { name: 'Oracle', driverClass: 'oracle.jdbc.OracleDriver', urlTemplate: 'jdbc:oracle:thin:@//{host}:{port}/{db}', dialect: 'oracle', icon: 'oracle', defaultPort: 1521 },
  { name: 'PostgreSQL', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'postgres', defaultPort: 5432 },
  { name: 'PrestoDB', driverClass: 'com.facebook.presto.jdbc.PrestoDriver', urlTemplate: 'jdbc:presto://{host}:{port}/{db}', dialect: 'trino', icon: 'presto', defaultPort: 8080 },
  { name: 'QuestDB', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'questdb', defaultPort: 8812 },
  { name: 'rqlite', driverClass: 'org.rqlite.jdbc.RqliteDriver', urlTemplate: 'jdbc:rqlite://{host}:{port}/{db}', dialect: 'sqlite', icon: 'rqlite', defaultPort: 4001 },
  { name: 'SAP ASE (Sybase ASE)', driverClass: 'com.sybase.jdbc4.jdbc.SybDriver', urlTemplate: 'jdbc:sybase:Tds://{host}:{port}/{db}', dialect: 'sybase', icon: 'sap', defaultPort: 4100 },
  { name: 'SAP HANA', driverClass: 'com.sap.db.jdbc.Driver', urlTemplate: 'jdbc:sap://{host}:{port}', dialect: 'postgres', icon: 'sap', defaultPort: 30015 },
  { name: 'SingleStore', driverClass: 'com.mysql.cj.jdbc.Driver', urlTemplate: 'jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true', dialect: 'mysql', icon: 'singlestore', defaultPort: 3306 },
  { name: 'Snowflake', driverClass: 'net.snowflake.client.jdbc.SnowflakeDriver', urlTemplate: 'jdbc:snowflake://{host}:{port}/?db={db}', dialect: 'postgres', icon: 'snowflake', defaultPort: 443 },
  { name: 'Spark SQL', driverClass: 'org.apache.hive.jdbc.HiveDriver', urlTemplate: 'jdbc:hive2://{host}:{port}/{db}', dialect: 'hive', icon: 'spark', defaultPort: 10000 },
  { name: 'SQL Server', driverClass: 'com.microsoft.sqlserver.jdbc.SQLServerDriver', urlTemplate: 'jdbc:sqlserver://{host}:{port};databaseName={db};encrypt=false', dialect: 'sqlserver', icon: 'sqlserver', defaultPort: 1433 },
  { name: 'StarRocks', driverClass: 'com.mysql.cj.jdbc.Driver', urlTemplate: 'jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true', dialect: 'mysql', icon: 'starrocks', defaultPort: 9030 },
  { name: 'Teradata', driverClass: 'com.teradata.jdbc.TeraDriver', urlTemplate: 'jdbc:teradata://{host}/DBS_PORT={port}/DATABASE={db}', dialect: 'postgres', icon: 'teradata' },
  { name: 'TiDB', driverClass: 'com.mysql.cj.jdbc.Driver', urlTemplate: 'jdbc:mysql://{host}:{port}/{db}?useSSL=false&allowPublicKeyRetrieval=true', dialect: 'mysql', icon: 'tidb', defaultPort: 4000 },
  { name: 'TimescaleDB', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'timescaledb', defaultPort: 5432 },
  { name: 'Trino', driverClass: 'io.trino.jdbc.TrinoDriver', urlTemplate: 'jdbc:trino://{host}:{port}/{db}', dialect: 'trino', icon: 'trino', defaultPort: 8080 },
  { name: 'Vastbase', driverClass: 'com.vastbase.jdbc.Driver', urlTemplate: 'jdbc:vastbase://{host}:{port}/{db}', dialect: 'postgres', icon: 'vastbase', defaultPort: 5432 },
  { name: 'Vertica', driverClass: 'com.vertica.jdbc.Driver', urlTemplate: 'jdbc:vertica://{host}:{port}/{db}', dialect: 'postgres', icon: 'vertica', defaultPort: 5433 },
  { name: 'YashanDB (mysql mode)', driverClass: 'com.yashandb.jdbc.Driver', urlTemplate: 'jdbc:yasdb://{host}:{port}/{db}?compatVector=mysql', dialect: 'mysql', icon: 'yashandb', defaultPort: 1688 },
  { name: 'YashanDB (yashan mode)', driverClass: 'com.yashandb.jdbc.Driver', urlTemplate: 'jdbc:yasdb://{host}:{port}/{db}', dialect: 'oracle', icon: 'yashandb', defaultPort: 1688 },
  { name: 'YugabyteDB', driverClass: 'org.postgresql.Driver', urlTemplate: 'jdbc:postgresql://{host}:{port}/{db}', dialect: 'postgres', icon: 'yugabytedb', defaultPort: 5433 },
]

const selectedTemplate = ref('')

function applyTemplate(name: string) {
  const tpl = templates.find(t => t.name === name)
  if (!tpl) return
  // Only prefill empty-ish fields the user hasn't customized yet? No — a
  // template choice is an explicit "use these defaults": overwrite the four
  // template-owned fields, keep the jar selection.
  form.name = tpl.name
  form.driverClass = tpl.driverClass
  form.urlTemplate = tpl.urlTemplate
  form.dialect = tpl.dialect
  form.icon = tpl.icon || ''
  form.defaultPort = tpl.defaultPort || 0
}

const editing = computed(() => !!props.plugin)
const jarFile = ref('')
const form = reactive<JdbcPluginConfig>(newJDBCPluginForm())

function newJDBCPluginForm(): JdbcPluginConfig {
  return { dbType: '', name: '', jar: '', driverClass: '', urlTemplate: '', dialect: '', icon: '', defaultPort: 0 }
}

watch(() => props.visible, (v) => {
  if (!v) return
  const src = props.plugin
  Object.assign(form, newJDBCPluginForm(), src || {}, { icon: src?.icon || '' })
  jarFile.value = src?.jar || ''
  selectedTemplate.value = ''
})

// The jar select carries file names only; the absolute path is rebuilt from
// the scanned jar list (files live in the drivers dir under the app data dir).
const jarsByFile = computed(() => {
  const m = new Map<string, JdbcDriverJar>()
  for (const j of props.jars || []) m.set(j.file, j)
  return m
})

function onJarChange(file: string) {
  const jar = jarsByFile.value.get(file)
  form.jar = jar?.path || ''
  // Selecting a jar always replaces the driver class with the jar's SPI
  // declaration (first one when a jar bundles several — the field stays
  // editable, and the hint below lists every candidate).
  const classes = jar?.classes || []
  if (classes.length > 0) {
    form.driverClass = classes[0]
  }
}

const driverHint = computed(() => {
  const classes = jarsByFile.value.get(jarFile.value)?.classes || []
  if (classes.length === 0) return t('settings.jdbcNoSpiClass')
  if (classes.length === 1) return classes[0]
  return t('settings.jdbcMultiSpiClass') + ' ' + classes.join(', ')
})

const driverPlaceholder = computed(() =>
  jarsByFile.value.get(jarFile.value)?.classes?.length
    ? t('settings.jdbcDriverClassPick')
    : t('settings.jdbcDriverClassPlaceholder'))

async function save() {
  if (!form.name.trim()) { ElMessage.error(t('settings.jdbcNameRequired')); return }
  if (!form.jar) { ElMessage.error(t('settings.jdbcJarRequired')); return }
  if (!form.driverClass.trim()) { ElMessage.error(t('settings.jdbcDriverClassRequired')); return }
  if (!form.urlTemplate.trim()) { ElMessage.error(t('settings.jdbcUrlTemplateRequired')); return }
  if (!form.dialect) { ElMessage.error(t('settings.jdbcDialectRequired')); return }
  const config: JdbcPluginConfig = { ...form }
  if (!config.dbType) {
    // Derive the type key from the plugin name (one jar may back several
    // plugins — e.g. a MySQL jar for both "MySQL" and "TiDB"), falling back
    // to the jar file name for names without ASCII characters. Collisions
    // get a numeric suffix so every plugin stays individually addressable.
    const slug = (v: string) => v.replace(/\.jar$/i, '').replace(/[^A-Za-z0-9]/g, '').toLowerCase()
    let base = slug(form.name.trim()) || slug(jarFile.value)
    if (!base) base = 'plugin'
    let key = 'jdbc_' + base
    for (let n = 2; (props.existingDbTypes || []).includes(key); n++) {
      key = 'jdbc_' + base + '-' + n
    }
    config.dbType = key
  }
  try {
    await JdbcSavePlugin(config)
    ElMessage.success(t('settings.jdbcSaved'))
    emit('saved')
    emit('update:visible', false)
  } catch (e: any) {
    // Save-time validation failures land here (incomplete config).
    ElMessage.error(backendError(e))
  }
}

function backendError(e: any): string {
  const m = String(e?.message || e)
  return m.replace(/^.*?error:/, '').trim() || m
}
</script>

<style scoped>
/* Same hint styling as ConnectionForm's .field-hint (the global stylesheet
   has no .field-hint rule — it is scoped there), so hint text matches the
   other dialogs' secondary text. */
.field-hint {
  color: var(--text-muted);
  font-size: 0.75rem;
  line-height: 1.4;
}
.icon-option {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}
</style>
