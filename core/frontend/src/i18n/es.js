// Spanish (default) dictionary. Flat, dot-namespaced keys grouped by the
// component that owns each string — see src/i18n/index.js for the
// t(key, vars) helper. To add another language: copy this file, translate
// every value (keep the {{placeholders}}), and register it in index.js's
// `dictionaries` map.
export default {
  // Shared across multiple components
  'common.close': 'Cerrar',
  'common.cancel': 'Cancelar',
  'common.save': 'Guardar',
  'common.create': 'Crear',
  'common.edit': 'Editar',
  'common.delete': 'Eliminar',
  'common.error': 'Error',
  'common.loading': 'Cargando…',
  'common.connect': 'Conectar',
  'common.disconnect': 'Desconectar',
  'common.testConnection': 'Probar conexión',
  'common.erDiagram': 'Diagrama ER',
  'common.backupRestore': 'Backup / Restore',
  'common.backup': 'Backup',
  'common.restore': 'Restore',
  'common.syncStructure': 'Sincronizar estructura',
  'common.username': 'Usuario',
  'common.password': 'Contraseña',
  'common.actions': 'Acciones',
  'common.null': 'NULL',
  'common.errorPrefix': 'Error: {{message}}',

  // App.jsx
  'app.connecting': 'Conectando…',
  'app.selectConnection': 'Selecciona o crea una conexión para empezar.',

  // Sidebar.jsx
  'sidebar.newConnection': '+ Nueva conexión',
  'sidebar.connectionsTitle': 'Conexiones',
  'sidebar.noConnections': 'Sin conexiones guardadas',
  'sidebar.editConnection': 'Editar conexión',
  'sidebar.deleteConnection': 'Eliminar conexión',
  'sidebar.confirmDeleteConnection': '¿Eliminar la conexión «{{name}}»?',
  'sidebar.testSuccess': '«{{name}}»: conexión exitosa.',
  'sidebar.testFailure': '«{{name}}»: {{message}}',
  'sidebar.connectError': 'No se pudo conectar a «{{name}}»: {{message}}',
  'sidebar.importCsvEllipsis': 'Importar CSV…',
  'sidebar.openTable': 'Abrir tabla',
  'sidebar.importCsvToTable': 'Importar CSV a esta tabla…',

  // Workspace.jsx query-tabs toolbar
  'topBar.selectDatabase': '— base de datos —',
  'topBar.run': 'Ejecutar',
  'topBar.stop': 'Detener',

  // ConnectionModal.jsx
  'connectionModal.editTitle': 'Editar conexión',
  'connectionModal.newTitle': 'Nueva conexión',
  'connectionModal.subtitle': 'Se guarda cifrada con tu contraseña maestra.',
  'connectionModal.name': 'Nombre',
  'connectionModal.namePlaceholder': 'Producción',
  'connectionModal.type': 'Tipo',
  'connectionModal.sqlitePath': 'Ruta del archivo .db',
  'connectionModal.sqlitePathPlaceholder': '/ruta/a/archivo.db',
  'connectionModal.host': 'Host',
  'connectionModal.hostPlaceholder': '127.0.0.1',
  'connectionModal.snowflakeAccount': 'Cuenta (account identifier)',
  'connectionModal.snowflakeAccountPlaceholder': 'miempresa-mi_cuenta',
  'connectionModal.port': 'Puerto',
  'connectionModal.dbFieldOracle': 'Servicio (service name)',
  'connectionModal.dbFieldFirebird': 'Ruta del archivo de base de datos',
  'connectionModal.dbFieldSnowflake': 'Base de datos inicial',
  'connectionModal.dbFieldInfluxdb2': 'Organización (org)',
  'connectionModal.passwordKeepPlaceholder': 'dejar en blanco para mantener la actual',
  'connectionModal.useSshTunnel': 'Usar túnel SSH',
  'connectionModal.sshHost': 'SSH Host',
  'connectionModal.sshPort': 'SSH Puerto',
  'connectionModal.sshUsername': 'SSH Usuario',
  'connectionModal.authentication': 'Autenticación',
  'connectionModal.privateKey': 'Llave privada',
  'connectionModal.sshPasswordPlaceholder': 'SSH Contraseña',
  'connectionModal.sshPasswordKeepPlaceholder': 'SSH Contraseña (en blanco = mantener actual)',
  'connectionModal.privateKeyPathPlaceholder': 'Ruta de la llave privada',
  'connectionModal.needsPasswordToTest': 'Vuelve a ingresar la contraseña para poder probar la conexión.',
  'connectionModal.testSuccess': 'Conexión exitosa.',
  'connectionModal.testing': 'Probando…',
  'connectionModal.saving': 'Guardando…',
  'connectionModal.saveChanges': 'Guardar cambios',

  // VaultGate.jsx
  'vaultGate.setupTitle': 'Crear contraseña maestra',
  'vaultGate.unlockTitle': 'Desbloquear vault',
  'vaultGate.setupSubtitle': 'Esta contraseña cifra tus conexiones guardadas. No se puede recuperar si la olvidas.',
  'vaultGate.unlockSubtitle': 'Ingresa tu contraseña maestra para ver tus conexiones.',
  'vaultGate.passwordPlaceholder': 'Contraseña maestra',
  'vaultGate.continue': 'Continuar',

  // EmbeddedConnectForm.jsx
  'embeddedConnect.portLabel': 'Puerto :{{port}}',
  'embeddedConnect.rememberCredentials': 'Recordar credenciales',

  // Workspace.jsx
  'workspace.queryTabLabel': 'Query {{n}}',
  'workspace.noTabsHint': 'Sin pestañas abiertas. Abre una tabla desde el árbol o crea una con "+".',
  'workspace.confirmDisconnect': '¿Desconectar «{{label}}»? Se cerrarán todas las pestañas de esta conexión.',
  'workspace.newTabTitle': 'Nueva pestaña',
  'workspace.newTabConnection': 'Conexión',
  'workspace.newTabSchema': 'Schema',

  // QueryEditor.jsx
  'queryEditor.placeholder': '-- Escribe tu SQL aquí\n-- SELECT * FROM tabla LIMIT 100',

  // ResultsPanel.jsx
  'resultsPanel.tabResults': 'Resultados',
  'resultsPanel.tabGraph': 'Grafo',
  'resultsPanel.tabChart': 'Gráfica',
  'resultsPanel.tabMessages': 'Mensajes',
  'resultsPanel.rowsCount': '{{count}} filas',
  'resultsPanel.msSuffix': '{{ms}} ms',
  'resultsPanel.emptyHint': 'Ejecuta una consulta para ver resultados',
  'resultsPanel.chartUnavailable': 'Graficar resultados aún no está disponible.',
  'resultsPanel.noMessages': 'Sin mensajes.',

  // EditableGrid.jsx
  'editableGrid.noPkWarning': 'Esta tabla no tiene una clave primaria detectada — la edición inline está deshabilitada.',
  'editableGrid.confirmDeleteRow': '¿Eliminar esta fila?',
  'editableGrid.addRow': 'Agregar fila',

  // ImportCsvModal.jsx
  'importModal.title': 'Importar CSV',
  'importModal.subtitle': 'Carga un archivo CSV y mapea sus columnas a una tabla existente.',
  'importModal.targetTable': 'Tabla destino',
  'importModal.tableNamePlaceholder': 'nombre_tabla',
  'importModal.schemaOptional': 'Schema (opcional)',
  'importModal.schemaPlaceholder': 'public',
  'importModal.csvFile': 'Archivo CSV',
  'importModal.columnMapping': 'Mapeo de columnas',
  'importModal.ignoreOption': '— ignorar —',
  'importModal.preview': 'Previsualización ({{count}} filas)',
  'importModal.progress': '{{done}}/{{total}} filas procesadas · {{errors}} errores',
  'importModal.rowError': 'Fila {{row}}: {{message}}',
  'importModal.importing': 'Importando…',
  'importModal.importButton': 'Importar {{count}} filas',

  // SchemaDiagram.jsx
  'schemaDiagram.title': 'Diagrama ER — {{database}}',
  'schemaDiagram.titleWithSchema': 'Diagrama ER — {{database}} / {{schema}}',
  'schemaDiagram.loading': 'Cargando esquema…',
  'schemaDiagram.legend': '{{tables}} tablas · {{edges}} relaciones — arrastra, rueda para zoom',
  'schemaDiagram.moreColumns': '+{{n}} más…',

  // BackupRestoreModal.jsx
  'backupRestore.subtitle': 'Dump lógico portable (CREATE TABLE best-effort + INSERT), no el formato binario nativo del motor.',
  'backupRestore.backupDescription': 'Genera y descarga un script .sql con todas las tablas de «{{database}}».',
  'backupRestore.generating': 'Generando…',
  'backupRestore.generateButton': 'Generar backup',
  'backupRestore.sqlFile': 'Archivo .sql',
  'backupRestore.restoring': 'Restaurando…',
  'backupRestore.restoreButton': 'Ejecutar restore',
  'backupRestore.tableReadError': '{{table}}: no se pudo leer ({{error}})',
  'backupRestore.backupComplete': 'Backup completo: {{count}} tablas.',
  'backupRestore.restoreComplete': 'Restore completo: {{count}} sentencias, {{errors}} errores.',
  'backupRestore.statementError': 'Sentencia {{n}}: {{message}}',
  'backupRestore.progressPlain': '{{done}}/{{total}}',
  'backupRestore.progressWithLabel': '{{done}}/{{total}} · {{label}}',

  // StructureSyncModal.jsx
  'structureSync.subtitle':
    'Compara «{{database}}» ({{dbType}}) contra otra conexión guardada y genera un script para alinear la estructura del destino con el origen.',
  'structureSync.targetConnection': 'Conexión destino',
  'structureSync.selectPlaceholder': '— selecciona —',
  'structureSync.targetDatabase': 'Base de datos destino',
  'structureSync.comparing': 'Comparando…',
  'structureSync.compareButton': 'Comparar',
  'structureSync.resultTitle': 'Resultado',
  'structureSync.summary':
    '{{missing}} tabla(s) faltante(s) en destino · {{diffs}} tabla(s) con diferencias de columnas · {{extra}} tabla(s) extra en destino (no se tocan)',
  'structureSync.downloadScript': 'Descargar script',
  'structureSync.applying': 'Aplicando…',
  'structureSync.applyButton': 'Ejecutar contra destino',
  'structureSync.applyErrors': '{{errors}} sentencias fallaron — revisa manualmente.',
  'structureSync.applySuccess': 'Script aplicado sin errores.',

  // GraphView.jsx
  'graphView.noNodes': 'Sin nodos para graficar.',
  'graphView.legend': '{{nodes}} nodos · {{edges}} relaciones — arrastra para mover, rueda para zoom, fondo para desplazar',
  'graphView.noProperties': 'Sin propiedades',

  // KeyBrowser.jsx
  'keyBrowser.confirmDeleteKey': '¿Eliminar la key "{{key}}"?',
  'keyBrowser.patternPlaceholder': 'patrón (ej. user:*)',
  'keyBrowser.searching': 'Buscando…',
  'keyBrowser.searchButton': 'Buscar',
  'keyBrowser.noResults': 'Sin resultados.',
  'keyBrowser.selectKeyHint': 'Selecciona una key para ver su valor.',
  'keyBrowser.noExpiration': 'sin expiración',
  'keyBrowser.doesNotExist': 'no existe',
  'keyBrowser.ttl': 'TTL: {{seconds}}s',

  // DetailsPanel.jsx
  'detailsPanel.title': 'DETALLES',
  'detailsPanel.tabTable': 'Tabla',
  'detailsPanel.tabInfo': 'Información',
  'detailsPanel.tableLabel': 'Tabla',
  'detailsPanel.columns': 'Columnas',
  'detailsPanel.indexes': 'Índices',
  'detailsPanel.noIndexes': 'Sin índices.',
  'detailsPanel.foreignKeys': 'Foreign Keys',
  'detailsPanel.noForeignKeys': 'Sin foreign keys.',
  'detailsPanel.engine': 'Motor: {{engine}}',
  'detailsPanel.database': 'Base de datos: {{database}}',
  'detailsPanel.schema': 'Schema: {{schema}}',

  // ThemeToggle.jsx
  'themeToggle.title': 'Cambiar tema',

  // EmbeddedConnectForm.jsx (connect button, shared visual weight with common.connect)
  'embeddedConnect.connecting': 'Conectando…',
}
