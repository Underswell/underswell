# Bosun

**Usted duerme. Bosun mantiene el trabajo en marcha.**

[English](../en/bosun.md)

En un barco, el capitán decide el rumbo. El contramaestre (*bosun* en inglés) coordina a la tripulación
y mantiene la cubierta en orden. En Underswell, usted decide hacia dónde va el proyecto. Bosun se ocupa
de la siguiente tarea, revisa los resultados y le consulta cuando hace falta su criterio.

Esta guía describe la primera versión de Bosun. Si quiere probarlo en un proyecto pequeño, siga
[Primeros pasos con Bosun](first-steps-bosun.md).

## Qué hace

Usted le escribe a Bosun en la consola web, con sus palabras, en español o en inglés:

> Agregue una búsqueda por nombre y después déjeme exportar la lista a un archivo.

Bosun divide el pedido en dos tareas. Empieza por la búsqueda. Los agentes de Underswell escriben la prueba
e implementan el cambio. Underswell ejecuta las pruebas dos veces en cada etapa. Por defecto, si las pruebas
pasan y el cambio se puede deshacer, Bosun lo incorpora. Después se ocupa de la exportación.

Mientras haya actividad, recibirá un informe cada 30 minutos. Si no hay novedades, Bosun guarda silencio.

## Cuándo le pregunta

Bosun le consulta cuando falta evidencia o necesita su criterio. Estos son algunos ejemplos.

- La prueba nueva se omitió, falló una sola vez o ya fallaba antes.
- El cambio parece contener una contraseña o una clave.
- El cambio afecta a la configuración de integración continua (CI) en GitHub Actions o GitLab.
- Dos tareas seguidas salieron mal.
- La acción no se podría deshacer.

Bosun conserva su lista mientras espera. Puede decirle **pare** en cualquier momento para que termine la
tarea en curso sin empezar otra.

## Su manera de trabajar

Bosun trae una lista de buenas prácticas, todas activadas. Usted las ve en una tabla y las cambia conversando.
No hay formularios que llenar.

| Práctica | Valor inicial | Usted podría decir |
|---|---|---|
| Empieza la siguiente tarea cuando termina una | de día y de noche | «Deténgase después de esta tarea» |
| Incorpora solo lo que sale en verde y se puede deshacer | sí | «Pregúnteme antes de incorporar algo» |
| Reintenta la tarea si se interrumpe la conexión | 1 vez | «No vuelva a intentar por su cuenta» |
| Se detiene y pregunta tras varias tareas apartadas seguidas | tras 2 | «Deténgase tras 3 tareas apartadas seguidas» |
| Detiene a un ayudante que tarda demasiado | 60 minutos | El tiempo no cambia en esta versión |
| Informa mientras hay actividad | cada 30 minutos | «Informe cada hora» |
| Decide lo que se puede deshacer y luego le avisa | sí | «Pregúnteme todo lo que toque la base de datos» |

También puede darle una regla suya: «No toque nunca la carpeta de pagos sin mí».
¿No recuerda qué cambió? Pregúntele: «¿Qué cambié?». Y para quitar una regla, dígale cuál: «Quite la regla de preguntarme antes de incorporar».

## Siempre activas

Estas cuatro se pueden hacer más estrictas. Nadie puede apagarlas, y Bosun tampoco:

- Los secretos nunca se leen, se muestran ni se copian.
- Bosun pregunta antes de hacer algo irreversible.
- Bosun solo detiene lo que él mismo inició.
- Bosun le indica qué dejó sin revisar.

La primera versión también exige tres condiciones para las pruebas.

1. La prueba nueva debe fallar antes del cambio.
2. Antes de incorporar el cambio, deben ejecutarse todas las pruebas.
3. Si una prueba falla, el fallo cuenta aunque el comando indique que todo salió bien.

## Lo que la primera versión no hace

- No envía nada a GitHub ni a ningún otro servidor. Sus cambios quedan en el proyecto, en su computadora.
- No manda correos ni mensajes. Usted conversa con él en la consola web.
- Con varias personas en una instalación, solo la primera cuenta le escribe.
- Trabaja con su propia lista, una tarea a la vez. Los planes que usted hace en Underswell siguen en sus manos.
- No promete código sin errores. Le muestra lo que quedó demostrado y lo que no.

## Cuánto cuesta

Como los demás agentes, Bosun usa su cuenta con el proveedor. Puede vigilar el trabajo, contar, preparar
informes, iniciar tareas e incorporar cambios sin recurrir a un modelo. Lo usa para entender sus mensajes
o interpretar una regla que requiera criterio. En un día sin actividad no consume tokens.

## De dónde viene

Durante semanas, la persona que desarrollaba Underswell describía los siguientes cambios antes de irse a dormir.
Por la noche, un asistente mantenía las tareas en marcha y revisaba la evidencia. Por la mañana, el informe
estaba listo. Así aprendimos qué decisiones podían esperar hasta el día siguiente y cuándo hacía falta
preguntar. Esa experiencia dio origen a Bosun.
