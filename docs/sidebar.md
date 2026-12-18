# Jerarquía del explorador

PostgreSQL, SQL Server, Snowflake y Oracle muestran **base de datos → esquema → tablas**, incluso con un solo esquema. Al expandir el esquema se cargan sus tablas.

En PostgreSQL, SQL Server y Snowflake, el menú contextual de la base permite crear esquemas incluso si aún no hay ninguno. Oracle lista los usuarios como esquemas y su controlador no ofrece esa acción.

Los motores con un esquema implícito mantienen los objetos directamente bajo la base. Redis conserva su explorador de claves.
