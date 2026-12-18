# Recordar credenciales en Condui

El formulario de acceso se centra horizontal y verticalmente en el espacio disponible bajo la barra de título. Si la ventana es baja, el formulario permite desplazarse para acceder a todos los campos.

En la ventana integrada de Navoro, marca **Recordar credenciales** y pulsa **Conectar**. Después de una conexión exitosa, Condui cifra el usuario y la contraseña con la clave de su bóveda. Se guarda un usuario por perfil SSH, motor normalizado y puerto.

Al volver a abrir la misma base, Navoro completa el usuario y muestra **Contraseña guardada en Condui**. Basta con pulsar **Conectar**. La contraseña guardada se aplica en Condui y no se envía a la interfaz. Para sustituirla, escribe otra y conecta con la opción marcada. Un fallo de autenticación conserva los datos anteriores.

- **Olvidar** elimina las credenciales de inmediato.
- Desmarcar **Recordar credenciales** las elimina tras la siguiente conexión exitosa.
- Si la bóveda no está disponible, sigue siendo posible conectar manualmente.
- SQLite mantiene la conexión automática por SFTP. Las conexiones independientes de Navoro utilizan su propia bóveda.

## Integración

La ventana y el servidor local de Condui deben incluir la actualización. El lanzador de desarrollo de Condui permite usar la copia de trabajo indicada por `NAVORO_DIR`. La versión publicada que fija Condui en su módulo Go no se modifica aquí.

La lectura de `/db-api/credentials` identifica la sesión SSH, el motor y el puerto. Devuelve `saved` y, cuando corresponde, `user`. La petición a `/db-api/connect` envía un puerto numérico, `useSaved` y la preferencia opcional `remember`. El botón **Olvidar** utiliza DELETE sobre el mismo recurso de credenciales.

El archivo antiguo `~/.condui/db-creds.json` no identifica el servidor SSH. Se deja intacto y no se importan sus datos automáticamente.
