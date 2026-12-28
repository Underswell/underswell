# Escribir una tarea

[English](../en/writing-a-task.md)

Esta página trata de un proyecto agregado con `underswell project add --open`.

## Antes de la primera tarea

El proyecto tiene que estar registrado: el comando muestra una línea que empieza con `registered:`. Si el agente
guardó cambios en su carpeta, o usted hizo commits, ejecute `underswell project sync`.

## Crearla

[Primeros pasos con la consola](first-steps-python.md) muestra cada paso con un ejemplo. En resumen:

1. Entre a **Tareas**, pulse **Crear tarea** y elija **Crear o corregir algo**.
2. **¿Qué debe cambiar?**: lo que usted quiere. **¿Cómo sabrás que funciona?**: un ejemplo con su resultado.
3. Pulse **Continuar a configurar las pruebas**. **Nuevo archivo de prueba**: el archivo de la prueba. **Prueba
   requerida**: el nombre de la prueba.
4. Deje la opción de ejecutarla de forma independiente y pulse **Crear tarea**.

## Un pedido que funciona

- Pida una sola cosa. Divida el trabajo grande en varias tareas, una después de otra.
- Diga qué debe pasar, con un ejemplo: "Un carrito de 100 con un código de 10 por ciento cuesta 90."
- Diga qué no debe cambiar.
- Si los conoce, nombre los archivos que hay que leer primero.
- Escriba todo lo que el agente necesita. No sabe lo que usted tiene en mente.

## El nombre de la prueba

La consola pide dos cosas: la ruta del archivo de prueba y el nombre de la prueba.

- La ruta empieza en la carpeta principal del proyecto.
- El nombre es el de una prueba, tal como lo muestra su herramienta de pruebas.
- Es una prueba que todavía no pasa: una nueva. Puede ir en un archivo nuevo o en uno que ya exista.

En la consola sencilla los dos van en una línea, en el campo **Product input**:

    {"version":1,"language":"open","required_test":"tests/test_cart.py::test_total_with_discount"}

## Qué pasa después

La tarea tiene tres pasos. El primero escribe la prueba; solo ese archivo puede cambiar, y se pueden agregar
archivos nuevos. La prueba tiene que fallar. El segundo hace que pase. El tercero ordena el código. Underswell
ejecuta las pruebas y luego las ejecuta otra vez. Cuando la tarea diga **Pendiente de revisión**, pulse **Revisar
candidato** y lea todo el cambio. Después pulse **Continuar a la decisión**, apruebe o rechace, y pulse **Solicitar
Land**. El motivo es opcional.

El segundo y el tercer paso pueden cambiar otros archivos de pruebas. **Evidencia** los nombra; revise esos cambios
con cuidado.

## Rechazos y qué hacer

Una tarea nunca se edita. Para corregirla, escriba una tarea nueva. Muchos mensajes aparecen en inglés, y las dos
consolas pueden decirlos con palabras algo distintas.

| Lo que ve | Qué significa | Qué hacer |
|---|---|---|
| The product refuses the product_input; no task was created. | La línea de la consola sencilla está mal. | Revise los tres campos, las comillas y el `::`. |
| An attempt is already open. | Hay otra tarea en marcha. | Espere a que termine y cree la suya. |
| The target ref is not at the base commit; no attempt was opened. | La rama avanzó. | Deje Base commit vacío y créela otra vez. Si usted hizo commits, ejecute antes `underswell project sync`. |
| the command for the new test ends with 0 without the change | La prueba ya pasa, o el comando no la ejecuta. | Pida algo que hoy falte y revise el nombre de la prueba. |
| there is no file ... with the new test | El primer paso no escribió ese archivo. | Revise la ruta. Diga en el pedido dónde va la prueba. |
| only ... may change for the new test | El primer paso cambió otros archivos. | Escriba el pedido otra vez e indique que primero se escriba solo la prueba. |
| Underswell could not run the test | Falló un paso de preparación o el comando de pruebas. El mensaje muestra las últimas líneas. | Ejecute `underswell project open NOMBRE`, cuente al agente qué falló y cree una tarea nueva. |
| the command for the new test ends with ... | La prueba sigue fallando después del cambio. | Haga el pedido más pequeño o más claro. |
| every matching case ... as skipped | La prueba se saltó. | Diga qué necesita la prueba o nombre otra. |
| broken by the change | Pruebas que antes pasaban ahora fallan. | Diga en el nuevo pedido qué debe seguir funcionando. |
| the second run did not agree | Dos ejecuciones del mismo código dieron resultados distintos. | Busque una prueba que dependa de la hora, del orden, de la red o de datos viejos. |
| a submodule may not change | El cambio tocó un submódulo de Git. | Haga ese cambio usted. |
| the review is incomplete | El cambio no se puede mostrar completo, por ejemplo porque es demasiado grande. | Divida el trabajo. |
| the final attempt did not succeed | La ejecución del agente falló. La página de la ejecución dice por qué. | Léala y escriba una tarea nueva. |
| the final attempt has no verdict | La comprobación todavía no terminó. | Espere. Si sigue así, infórmelo. |
| Refused: ... (observed ...) al pulsar Land | La rama avanzó desde que empezó la tarea. | Ejecute `underswell project sync` y cree la tarea otra vez. |
| Too many sign-in attempts; wait 5 minutes. | Demasiados intentos de entrada fallidos. | Espere 5 minutos. |
