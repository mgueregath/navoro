# navoro — roadmap de features

Lista de features inspiradas en herramientas como Navicat Premium, priorizadas por uso esperado (de más a
menos frecuente en el día a día de explorar/administrar bases de datos). Este documento cubre los puntos 1–7;
el resto de la lista original (constructor visual de queries, jobs programados, generador de datos, perfilado,
BI/dashboards, data dictionary, colaboración en la nube, auth enterprise, pipeline builder de MongoDB, pub/sub
de Redis) queda fuera de este ciclo.

Estado: 🔲 planeado · 🟡 en progreso · ✅ implementado

---

## 1. ✅ Editor SQL con autocompletado + resaltado de sintaxis

**Problema actual**: `QueryEditor` es un `<textarea>` plano, sin resaltado ni ayuda alguna.

**Alcance**: migrar a CodeMirror 6 (vía `@uiw/react-codemirror`, dependencia liviana vs. Monaco) con:
- Resaltado de sintaxis SQL (también usado como aproximación razonable para CQL/Cypher/Flux).
- Autocompletado de palabras clave SQL más nombres de tablas/columnas del esquema activo (cargados de forma
  perezosa vía las APIs de introspección ya existentes).
- Atajo Cmd/Ctrl+Enter para ejecutar (se mantiene).
- Tema claro/oscuro acorde a la paleta de marca.

**Motores**: todos (el resaltado SQL es una aproximación aceptable incluso para CQL/Cypher/Flux).

## 2. ✅ Grid de resultados editable

**Problema actual**: el grid de resultados es de solo lectura.

**Alcance**: cuando una pestaña de query proviene de abrir una tabla desde el árbol (no de SQL libre), el
grid permite:
- Editar celdas inline (genera `UPDATE ... WHERE <PK>` al guardar la fila).
- Agregar una fila nueva (genera `INSERT`).
- Eliminar una fila (genera `DELETE ... WHERE <PK>`).

**Límites**: requiere que la tabla tenga columnas marcadas como `PK` (ya expuesto por `GetColumns`) y que la
pestaña esté vinculada a una tabla concreta (no a un JOIN ni a SQL arbitrario). Motores no relacionales
(Neo4j/Influx) quedan fuera; KV (Redis/Elasticsearch/MongoDB) ya tienen su propio editor de valores.

## 3. ✅ Exportar resultados (CSV / JSON)

**Alcance**: botones en el panel de resultados para exportar el resultado actual como CSV (RFC 4180, abre
directo en Excel) o JSON, generado y descargado enteramente en el cliente — sin cambios de backend.

## 4. ✅ Importar CSV a una tabla

**Alcance**: modal para seleccionar un archivo CSV, mapear columnas del archivo a columnas de la tabla
destino (auto-mapeo por nombre, editable), previsualizar las primeras filas, e insertar en lotes con barra de
progreso y reporte de errores por fila.

**Límites**: motores `Driver` relacionales/CQL únicamente (usa `INSERT` de una fila por vez para máxima
compatibilidad entre motores); no aplica a Neo4j/Influx ni a los motores KV.

## 5. ✅ Diagrama ER completo del esquema

**Problema actual**: el panel de Detalles ya muestra un mini-ER por tabla (solo sus FKs directas); falta una
vista del esquema completo.

**Alcance**: nueva vista que dibuja todas las tablas de la base de datos/esquema activo como nodos
(rectángulo con lista de columnas, PK/FK marcadas) conectados por sus foreign keys, reutilizando el mismo
layout de fuerzas ya construido para la visualización de grafos de Neo4j (arrastrar, zoom, pan).

## 6. ✅ Backup / Restore

**Alcance**: backup lógico portable (no el formato binario nativo de cada motor) — genera un script `.sql`
con `CREATE TABLE` (best-effort, a partir de los tipos que cada motor ya reporta) + `INSERT` de todas las
filas, descargable desde la UI. Restore sube ese script y lo ejecuta sentencia por sentencia contra una
conexión, reportando progreso y errores.

**Por qué lógico y no nativo**: usar `pg_dump`/`mysqldump`/etc. requeriría tener esos binarios instalados en
la máquina del usuario y manejar su instalación/versión por plataforma — no es viable de forma confiable
dentro de la app. El dump lógico funciona igual en los tres modos de conexión (directa, SSH, embebida) sin
dependencias externas, al costo de no preservar triggers/stored procedures/tipos exóticos.

**Límites**: motores `Driver` relacionales/CQL únicamente.

## 7. ✅ Comparación y sincronización de estructura entre conexiones

**Alcance**: comparar el esquema de una tabla (o de todas las tablas de una base) entre dos conexiones
abiertas — columnas agregadas/eliminadas/con tipo distinto, tablas faltantes — y generar un script
`ALTER TABLE`/`CREATE TABLE` de sincronización que el usuario revisa antes de ejecutar.

**Alcance reducido (MVP) — dejado explícito**: esta primera versión compara **estructura**, no datos. Un
diff/sync de filas (fila por fila, con detección de conflictos) es sustancialmente más complejo y queda como
extensión futura, no cubierta en este ciclo.

---

## Fuera de este ciclo

Constructor visual de queries, jobs programados/automatización, generador de datos de prueba, perfilado de
datos, BI/dashboards con gráficas, generador de documentación (data dictionary), colaboración en la nube,
autenticación enterprise (LDAP/Kerberos/MFA/SSO), pipeline builder de MongoDB, pub/sub de Redis.
