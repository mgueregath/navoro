# Jerarquía del explorador

PostgreSQL, SQL Server, Snowflake y Oracle muestran **base de datos → esquema → tablas**, incluso con un solo esquema. Al expandir el esquema se cargan sus tablas.

En PostgreSQL, SQL Server y Snowflake, el menú contextual de la base permite crear esquemas incluso si aún no hay ninguno. Oracle lista los usuarios como esquemas y su controlador no ofrece esa acción.

Los motores con un esquema implícito mantienen los objetos directamente bajo la base. Redis conserva su explorador de claves.

## Vista previa de tablas

Un clic en una tabla muestra sus detalles a la derecha y abre una pestaña transitoria con el título en cursiva. La consulta inicial solicita hasta 100 filas. Al seleccionar otra tabla se reutiliza esa pestaña. Si la tabla ya está abierta, se activa su pestaña y se conservan la consulta y los resultados.

Para conservar la pestaña, haz doble clic en la tabla o en el título de la pestaña. También queda fija al editar el SQL, ejecutar manualmente la consulta, usar EXPLAIN u ordenar los resultados. El SELECT automático inicial mantiene la pestaña transitoria. La opción «Abrir tabla» del menú contextual abre una pestaña fija.

## Caché en memoria

- Las columnas, índices y claves foráneas se reutilizan durante 5 minutos por conexión, base, esquema y tabla. Hay un máximo de 600 entradas entre los tres tipos de metadatos. Los lectores simultáneos comparten la misma solicitud. La importación CSV y la sincronización de estructuras consultan las columnas directamente.
- Al volver a una tabla cuya vista previa fue reemplazada, se reutiliza el resultado del SELECT automático durante 30 segundos. Se guardan hasta 20 resultados, identificados por conexión, base y SQL generado. Se excluyen respuestas fallidas, canceladas o de más de 1.000.000 de unidades UTF-16 al serializarlas como JSON.
- Ambos límites son globales y se descartan primero las entradas menos usadas recientemente. Los plazos cuentan desde la respuesta y no se renuevan al leer. No se escribe en disco.
- Ejecutar SQL manualmente, usar EXPLAIN, editar datos, importar, restaurar, cambiar estructuras o desconectar invalida ambas cachés de esa conexión. Bloquear la bóveda vacía todas las entradas.
- Los cambios externos pueden tardar en reflejarse. La caducidad se comprueba al consultar la caché y no actualiza pestañas ya abiertas. Usa **Ejecutar** para volver a consultar los datos.

## Precarga al conectar

Al recibir la lista de bases, el explorador inicia hasta dos tareas en segundo plano por conexión activa. Se puede navegar mientras avanza la precarga. Si una rama ya se está consultando, el explorador espera esa solicitud y reutiliza su respuesta. Al cambiar o contraer la conexión se detiene la cola pendiente. Las solicitudes en curso pueden terminar.

- **PostgreSQL** usa `GET /db-api/postgres-catalog` con `connId` y `db`. Una consulta por base obtiene esquemas visibles, incluso vacíos, tablas, columnas, claves primarias, índices y claves foráneas. La caché conserva hasta 32 catálogos durante 5 minutos. Si falla el catálogo, se usan las consultas individuales.
- **Otros motores con árbol** precargan primero los listados y después los detalles con los métodos de cada controlador. La caché de listados admite 600 entradas durante 5 minutos. Los motores con explorador de claves quedan fuera.
- **Detalles y autocompletado** reutilizan los metadatos del esquema seleccionado. La precarga no ejecuta el SELECT de vista previa. Los cambios que invalidan los metadatos también vacían los catálogos y listados de la conexión.
