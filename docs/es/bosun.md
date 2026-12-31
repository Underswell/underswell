# Bosun

**Usted duerme. Bosun mantiene el trabajo en marcha.**

[English](../en/bosun.md)

> Para probarlo paso a paso: [Primeros pasos con Bosun](first-steps-bosun.md).
> Esta página cuenta lo que hace su primera versión.

En un barco, el *bosun* (el contramaestre) es quien mantiene a la tripulación trabajando y la cubierta en orden
mientras el capitán decide el rumbo. En Underswell, el capitán es usted.

## Qué hace

Usted le escribe a Bosun en la consola web, con sus palabras, en español o en inglés:

> Agregue una búsqueda por nombre y después déjeme exportar la lista a un archivo.

Bosun convierte eso en una lista de tareas pequeñas y las va haciendo, una tras otra:

1. Empieza la primera tarea. Los agentes de Underswell escriben la prueba y el cambio.
2. Underswell ejecuta él mismo las pruebas, cada vez dos veces.
3. Cuando todo lo necesario queda demostrado, Bosun incorpora el cambio a su proyecto. Si falta algo, le pregunta.
4. Empieza la siguiente.

Mientras pasa algo, usted recibe un informe cada 30 minutos. Cuando no pasa nada, guarda silencio.

## Cuándo le pregunta

Bosun no adivina lo que le toca decidir a usted. Le pregunta, por ejemplo, cuando:

- una prueba no demuestra lo que debía: se omitió, falló una sola vez o ya fallaba antes;
- un cambio parece contener una contraseña o una clave;
- un cambio toca lo que su proyecto ejecuta solo en un servidor (su CI: GitHub Actions o GitLab);
- dos tareas seguidas no salieron bien;
- algo no se podría recuperar después.

Nada se pierde mientras lo espera. Diga **pare** en cualquier momento: no empieza nada nuevo, y lo que ya estaba en
marcha llega a su fin.

## Su manera de trabajar

Bosun trae una lista de buenas prácticas, todas activadas. Usted las ve en una tabla y las cambia conversando.
No hay formularios que llenar.

| Práctica | Al principio | Usted podría decir |
|---|---|---|
| Empieza la siguiente tarea cuando termina una | de día y de noche | «Deténgase después de esta tarea» |
| Incorpora solo lo que sale en verde y se puede deshacer | sí | «Pregúnteme antes de incorporar algo» |
| Vuelve a empezar lo que la red cortó | 1 vez | «No vuelva a intentar por su cuenta» |
| Se detiene y pregunta tras varias tareas apartadas seguidas | tras 2 | «Deténgase tras 3 tareas apartadas seguidas» |
| Detiene a un ayudante que tarda demasiado | 60 minutos | El tiempo no cambia en esta versión |
| Un informe mientras pasa algo | cada 30 minutos | «Informe cada hora» |
| Decide lo que se puede deshacer y luego le avisa | sí | «Pregúnteme todo lo que toque la base de datos» |

También puede darle una regla suya: «No toque nunca la carpeta de pagos sin mí».
¿No recuerda qué cambió? Pregúntele: «¿Qué cambié?». Y para quitar una regla, dígale cuál: «Quite la regla de preguntarme antes de incorporar».

## Siempre activas

Estas cuatro se pueden hacer más estrictas. Nadie puede apagarlas, y Bosun tampoco:

- Los secretos nunca se leen, se muestran ni se copian.
- Lo que no se pueda recuperar se pregunta antes.
- Solo termina lo que él mismo empezó.
- Dice lo que no revisó.

En la primera versión hay tres más que no se apagan: la prueba nueva tiene que fallar antes del cambio, todas las
pruebas se corren antes de incorporar, y una falla es una falla, aunque el comando diga que salió bien.

## Lo que la primera versión no hace

- No envía nada a GitHub ni a ningún otro servidor. Sus cambios quedan en el proyecto, en su computadora.
- No manda correos ni mensajes. Usted conversa con él en la consola web.
- Con varias personas en una instalación, solo la primera cuenta le escribe.
- Trabaja con su propia lista, una tarea a la vez. Los planes que usted hace en Underswell siguen en sus manos.
- No promete código sin errores. Le muestra lo que quedó demostrado y lo que no.

## Cuánto cuesta

Bosun usa la cuenta que usted ya tiene con su proveedor, como todos los agentes de Underswell. La mayor parte de su
trabajo es código común que no usa ningún modelo: vigilar, contar, informar, empezar, incorporar. Un modelo se usa
para entender lo que usted escribe, y cuando una de sus reglas necesita criterio. En un día tranquilo no gasta nada.

## De dónde viene

Underswell se construyó así. Durante semanas, una persona decía lo que quería y se iba a dormir, y un asistente
mantenía las tareas en marcha, revisaba la evidencia e informaba por la mañana. Bosun es lo que aprendimos de eso,
convertido en parte del producto.
