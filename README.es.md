# Underswell

**Trabajo hecho por agentes. Resultados respaldados por evidencia.**

[English](README.md) · [www.underswell.ai](https://www.underswell.ai)

Underswell le permite desarrollar software con agentes de IA en su propia máquina. Puede empezar con una
carpeta vacía o con un proyecto en marcha. Describa el cambio con sus palabras y abra el navegador para ver
el código, las pruebas y los resultados. Usted decide qué se incorpora al proyecto.

[Probar el ejemplo en Python](docs/es/first-steps-python.md#empiece-aquí-seis-pasos) · [Instalar Underswell](#instalación) · [Invitar a otra persona](docs/es/people.md)

## Por qué empezamos por la prueba

Imagine que le pide a un agente que agregue un descuento a su tienda. Hay dos artículos en el carrito, uno
de 60 y otro de 40. Con un 10 % de descuento, espera pagar 90. El agente le dice que todas las pruebas pasan.
**¿Habrían detectado esas pruebas que faltaba el descuento?**

Esa pregunta explica por qué usamos el desarrollo guiado por pruebas (TDD). En Underswell puede ver cómo
la prueba falla con el código original y pasa después del cambio. Underswell ejecuta las pruebas por su cuenta
para que usted pueda revisar la evidencia junto al código.

**Underswell se construye con Underswell.** Nuestros cambios pasan por las mismas tareas, pruebas y revisiones.

[La prueba que faltaba](docs/es/Underswell-La-prueba-que-faltaba.pdf) · Carta de Danilo, fundador de Audeliz (PDF, 12 páginas, 1 de enero de 2027).

[La bitácora del capitán](docs/es/journal/README.md) · El día a día de construir Underswell, incluidos los tropiezos.

## Una tarea, desde las palabras hasta el commit

1. **Agregue la carpeta del proyecto.** Un agente averigua cómo ejecutarlo. Underswell repite los pasos en un
   contenedor nuevo para comprobar que funcionan.
2. **Describa el cambio.** Dé un ejemplo como el del descuento e indique el nombre de la prueba que debe demostrarlo.
3. **Red.** Un agente escribe la prueba. Tiene que fallar con el código original.
4. **Green y Refactor.** Los agentes hacen que la prueba pase y después ordenan el código. En cada etapa,
   Underswell ejecuta las pruebas dos veces. Si falla una que antes pasaba, el cambio se detiene.
5. **Revise el resultado.** Lea el cambio completo en el navegador, incluidas las modificaciones a las pruebas.
   Puede aprobarlo o rechazarlo.
6. **Incorpore el cambio.** Pulse **Land** para incorporar el commit aprobado a su proyecto.

Las pruebas le dicen qué casos funcionaron. Por ejemplo, un total de 90 dice poco sobre un carrito sin descuento.
Antes de aprobar el cambio, compruebe que las pruebas cubren los casos que le importan.

## ¿Qué modelo de IA funciona mejor en su proyecto?

Empiece con un error que conozca bien. Guárdese un ejemplo que lo reproduzca y déjelo fuera de la
descripción de la tarea. Le servirá para comprobar la solución por su cuenta.

En **Operaciones → Ver asignaciones**, elija el proveedor y el modelo para cada rol. Puede conectar
Claude Code, Codex, OpenCode y GitHub Copilot a la vez. Vea [cómo asignar los modelos](docs/es/install.md#varios-proveedores).

Para comparar dos modelos, pida el mismo cambio a cada uno en copias separadas del mismo commit.
Cambie solo el modelo del rol que quiere evaluar. ¿La prueba nueva detectó el error antes del arreglo?
¿Pasa ahora el ejemplo que se guardó? Compare los cambios, los reintentos, el tiempo y el coste,
incluidos los intentos fallidos.

**¿Adónde va su código?** Underswell se ejecuta en su infraestructura. Si usa un proveedor externo,
este recibe su código aunque el modelo sea gratuito o sus pesos se puedan descargar. Algunas ofertas
gratuitas son temporales. Antes de enviar código, consulte [las condiciones de cada modelo en OpenCode](https://opencode.ai/docs/console/models/#privacy).

**En pruebas.** Estamos probando modelos de pesos abiertos en nuestras propias máquinas. También estudiamos
cómo combinar modelos locales y externos. En la 0.60 aún no hemos verificado el proceso completo sin Internet.

## Conozca a Bosun

**Usted duerme. Bosun mantiene el trabajo en marcha.**

Cuéntele a Bosun en la consola web qué quiere cambiar. Bosun divide el trabajo en tareas pequeñas y las hace
una por una. De forma predeterminada, incorpora los cambios que pasan las pruebas y se pueden deshacer.
Cuando necesita su criterio, le pregunta. ¿Prefiere revisar cada cambio? Dígale «Pregúnteme antes de incorporar algo».

[Conozca a Bosun](docs/es/bosun.md) · [Primeros pasos con Bosun](docs/es/first-steps-bosun.md)

Bosun es gratuito y viene incluido en las imágenes oficiales. Su código es privado. Si compila Underswell
a partir de este repositorio, funcionará sin Bosun y no podrá agregar nombres a su lista de modelos.

## Qué necesita

- [Linux en x86_64](docs/es/install.md), [Windows 10 (22H2) u 11 con WSL2](docs/es/windows.md) o una
  [Mac con chip de Apple](docs/es/mac.md) y macOS 13 o posterior.
- Docker y Git. En Linux, use Docker sin privilegios de administrador (rootless). En Windows y Mac, el instalador
  configura Docker por usted.
- Al menos 10 GiB libres en Linux. Las guías de Windows y Mac piden 20 GB. Reserve más espacio para proyectos grandes.
- Una cuenta de Claude o ChatGPT, una clave de OpenCode o una cuenta de GitHub Copilot. Usted paga a su proveedor el consumo de los agentes.

> **Antes de agregar un proyecto**, revise si sus archivos contienen credenciales. Underswell se ejecuta en su
> máquina, pero su proveedor de IA recibe el código. Consulte los detalles del [modo abierto](#modo-abierto).

## Instalación

En Linux:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install.sh | sh

En Windows, en una ventana normal de PowerShell:

    irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

En una Mac, en Terminal:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

**¿Primera vez?** [Pruebe un proyecto pequeño en Python en seis pasos](docs/es/first-steps-python.md#empiece-aquí-seis-pasos).
Podrá seguir el ejemplo del descuento desde la primera prueba que falla hasta el commit en su carpeta.

**¿Ya tiene un proyecto?** Sustituya el nombre y la ruta del ejemplo por los suyos. En una Mac, abra una ventana
nueva de Terminal y use un proyecto dentro de su carpeta personal.

    underswell up
    underswell login claude
    underswell project add --open mi-proyecto /ruta/de/mi-proyecto

`underswell up` muestra una dirección. Ábrala para elegir su contraseña o ejecute `underswell enroll` en la
terminal. Si usa ChatGPT, sustituya el comando de inicio de sesión de Claude por `underswell login codex`.
Si usa OpenCode, escriba `underswell login opencode`. Si usa GitHub Copilot, escriba `underswell login copilot`.
Puede conectar más de uno: todos los proveedores conectados funcionan a la vez. Vea [su proveedor](docs/es/install.md#5-su-proveedor).

Abra la consola web en `http://127.0.0.1:7421/app/`. Allí también puede llevar [su propia lista de modelos](docs/es/install.md#su-propia-lista-de-modelos).

**¿Ya lo tiene?** Desde la 0.60, un solo comando actualiza: `underswell upgrade`. Desde la 0.59 o una anterior, vea
[Actualizar](docs/es/install.md#actualizar-y-volver-atrás).

## Modo abierto

Con `project add --open` puede usar su carpeta tal como está, sin elegir un lenguaje ni escribir un archivo
de configuración. Si el agente no consigue ejecutar el proyecto, le explica qué falló o le pide ayuda.

- **Código y credenciales.** El proveedor que conecte recibe el código. El proyecto usa las claves y
  contraseñas que haya en sus archivos.
- **Servicios externos.** Por defecto, los contenedores del proyecto no pueden acceder a los servidores externos
  de su configuración. Con `--real-services`, los agentes pueden acceder a ellos y hacer cambios reales allí.
- **Turnos rechazados.** Cuando Underswell rechaza un turno de un agente, por ejemplo porque contestó un modelo
  distinto del que usted pidió, nada de ese turno entra en su proyecto.
- **Historial de Git.** Si la carpeta no tiene un repositorio Git, Underswell lo crea y hace el primer commit.
  Cuando un cambio pasa las comprobaciones, Underswell puede guardarlo en la rama que usted agregó.

## Trabajar en equipo

Cada persona tiene su propia cuenta. Todos pueden invitar o quitar personas, cambiar los ajustes y aprobar trabajo.
Solo la primera cuenta puede escribirle a Bosun. Antes de compartir la instalación, consulte
[cómo invitar a alguien y revisar la actividad](docs/es/people.md).

## Lo que todavía no hace

- En Windows, Underswell funciona con WSL2. En Mac, usa su propio entorno Linux. Por ahora lo hemos probado
  en una sola Mac. No se admiten las Mac con chip Intel ni otras computadoras ARM.
- Solo hay un proyecto activo a la vez.
- Las versiones no están firmadas. Las descargas se verifican por SHA-256 y las imágenes por su huella (digest).
- Las copias de seguridad quedan en la misma máquina.
- Después de actualizar solo se puede volver una versión atrás.

## Licencia

Underswell tiene el **código fuente disponible** (source available) bajo la Elastic License 2.0. Puede usarlo y
adaptarlo para su propio trabajo. Para ofrecerlo a otros como servicio alojado o administrado se necesita un
permiso aparte. Los términos exactos están en [LICENSE](LICENSE).

La consola web y Bosun son gratuitos y de código cerrado. Cada uno tiene su propia licencia.
Puede leer aquí la [licencia de Bosun](BOSUN-LICENSE.txt). La de la consola se incluye con cada versión.

## Guías

- [Instalar, actualizar y quitar](docs/es/install.md)
- [Windows (WSL2)](docs/es/windows.md)
- [Mac con chip de Apple](docs/es/mac.md)
- [Conozca a Bosun](docs/es/bosun.md)
- [Primeros pasos con Bosun](docs/es/first-steps-bosun.md)
- [Primeros pasos con la consola: dos ejemplos en Python](docs/es/first-steps-python.md)
- [Escribir una tarea](docs/es/writing-a-task.md)
- [Más personas: usuarios, correo y quién hizo qué](docs/es/people.md)
- [Ejecutar el proyecto en otra máquina](docs/es/prepare-a-machine.md)
- [Informar un problema](CONTRIBUTING.es.md)

## El ADN de Underswell

Las personas deciden.<br>
Las máquinas trabajan.<br>
Cada decisión queda registrada.

*Nuestro software evoluciona. Nuestro ADN no.*

[Qué registra la consola y qué queda fuera](docs/es/people.md#quién-hizo-qué) · [hi@underswell.ai](mailto:hi@underswell.ai)
