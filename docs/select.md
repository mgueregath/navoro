# Selectores de formularios

Los 11 selectores de la interfaz usan `frontend/src/components/Select.jsx`. El campo conserva la clase `input` y las dimensiones de cada barra de herramientas. El menú utiliza los colores del tema activo y se monta en el cuerpo del documento para evitar recortes dentro de los modales.

El componente recibe una etiqueta accesible, un valor y opciones de texto. La función `onChange` recibe directamente el valor seleccionado como cadena.

Las flechas recorren las opciones. Inicio y Fin saltan a los extremos y escribir busca por prefijo. Intro o Espacio confirman la opción. Escape cierra sin cambiar el valor.
