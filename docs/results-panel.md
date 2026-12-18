# Ajuste del panel de resultados

El editor ocupa inicialmente el 40 % del alto disponible y los resultados el 60 %. El borde superior de los resultados tiene una zona de arrastre de 8 px y muestra un cursor de ajuste vertical.

Arrastra hacia arriba para ampliar los resultados o hacia abajo para reducirlos. También puedes enfocar el separador con Tab y usar las flechas arriba y abajo en pasos de 5 puntos porcentuales. Cada panel conserva al menos el 15 % del espacio disponible.

La proporción se mantiene al cambiar entre consultas y se restablece al salir de la vista de consultas.

Durante el arrastre se bloquea la selección de texto en los resultados para evitar que se resalte la cabecera. Al soltar el separador se puede volver a seleccionar y copiar texto.

El separador mantiene el cursor vertical sobre toda la ventana mientras captura el puntero. Al soltar o cancelar el arrastre, se retira la capa transparente que fija el cursor.

## Ejecución y carga

Cada pestaña conserva su propio estado de ejecución. Al abrir una tabla con un clic o doble clic, ejecutar SQL, ordenar los resultados o usar EXPLAIN, la pestaña muestra un indicador giratorio. También se muestra si la pestaña queda en segundo plano.

Al iniciar la ejecución se descartan las filas, el error y el tiempo anteriores. El panel muestra «Cargando…» hasta recibir la respuesta. Si falla la consulta, se abre Mensajes. Al detenerla, la grilla queda vacía.

## Pool de solicitudes

La interfaz organiza las solicitudes por identificador de conexión, independientemente del motor. Cada pool admite hasta cuatro solicitudes simultáneas. Las consultas tienen prioridad sobre las lecturas de la interfaz y estas sobre la precarga y el autocompletado. Las tareas de fondo ocupan como máximo dos lugares y las lecturas dejan el último disponible para consultas. Las solicitudes ya iniciadas continúan hasta terminar o ser canceladas.

Detener una consulta en espera la retira de la cola. Si ya empezó, se cancela la petición HTTP y se propaga la cancelación de SQL y EXPLAIN al controlador. El efecto en el servidor depende del motor. Al desconectar se cancelan las solicitudes pendientes de esa conexión. Cada controlador administra sus propias conexiones físicas.
