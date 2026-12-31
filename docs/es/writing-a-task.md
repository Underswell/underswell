# Escribir una tarea

[English](../en/writing-a-task.md)

Empiece con un ejemplo que pueda comprobar. «Si el carrito suma 100 y aplico un descuento del 10 %, debo
pagar 90. Sin descuento, el total debe seguir siendo el mismo». Así el agente sabe qué debe cambiar y qué
debe seguir funcionando.

## Antes de la primera tarea

Esta guía supone que agregó el proyecto con `underswell project add --open`. Para confirmar que quedó
registrado, busque una línea que empiece por `registered:`. Si el agente guardó cambios en su carpeta o
usted hizo commits, ejecute `underswell project sync` antes de crear la tarea.

## Crearla

[Primeros pasos con la consola](first-steps-python.md) muestra cada paso con un ejemplo. En resumen:

1. Entre a **Tareas**, pulse **Crear tarea** y elija **Crear o corregir algo**.
2. **¿Qué debe cambiar?**: lo que usted quiere. **¿Cómo sabrás que funciona?**: un ejemplo con su resultado.
3. Pulse **Continuar a configurar las pruebas**. **Nuevo archivo de prueba**: el archivo de la prueba. **Prueba
   requerida**: el nombre de la prueba.
4. Deje la opción de ejecutarla de forma independiente y pulse **Crear tarea**.

## Un pedido que funciona

Pida un cambio por tarea. Incluya los datos de entrada, el resultado esperado y lo que debe seguir
funcionando. Si sabe qué archivos conviene leer primero, indíquelos. Divida los pedidos grandes en tareas
separadas e incluya en cada una el contexto que necesita el agente.

## El nombre de la prueba

Elija una prueba nueva que aún no pase. Puede ir en un archivo nuevo o en uno que ya exista. Para el ejemplo
del carrito, los dos campos podrían quedar así.

| Campo | Ejemplo |
|---|---|
| Ruta desde la carpeta principal del proyecto | `tests/test_cart.py` |
| Nombre tal como lo muestra su herramienta de pruebas | `test_total_with_discount` |

En la consola sencilla, escriba los dos valores en una sola línea en **Product input**.

    {"version":1,"language":"open","required_test":"tests/test_cart.py::test_total_with_discount"}

## Qué pasa después

1. **Red.** El agente escribe la prueba, que debe fallar. De los archivos existentes, solo puede modificar
   el archivo de prueba indicado. También puede agregar archivos nuevos.
2. **Green.** El agente hace que la prueba pase.
3. **Refactor.** El agente ordena el código.

Underswell ejecuta las pruebas dos veces. Cuando vea **Pendiente de revisión**, pulse **Revisar candidato** y lea
todo el cambio. **Revise también los demás archivos de pruebas que aparecen en Evidencia.** El segundo y el
tercer paso pueden modificarlos.

Pulse **Continuar a la decisión** para aprobar o rechazar el cambio. El motivo es opcional. Si lo aprueba,
pulse **Solicitar Land**.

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
