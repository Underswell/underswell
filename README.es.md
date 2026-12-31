# Underswell

**Trabajo hecho por agentes. Resultados respaldados por evidencia.**

[English](README.md) · [www.underswell.ai](https://www.underswell.ai)

¿Empieza un proyecto nuevo o ya tiene uno en marcha? Diga con sus palabras lo que quiere lograr.
Underswell pone a trabajar en ello a agentes de inteligencia artificial, en su propia computadora. Ejecuta él
mismo las pruebas y le muestra qué cambió y qué lo demuestra. Usted tiene la última palabra.

**Underswell se construye con Underswell.** Sus propios cambios pasan por las mismas tareas, pruebas y revisión
que pasarán los de usted.

## Una tarea, desde las palabras hasta el commit

1. Usted agrega la carpeta del proyecto. Un agente averigua cómo ponerlo a funcionar y Underswell repite esos
   pasos en un contenedor nuevo para comprobarlos.
2. Usted escribe lo que quiere, con palabras comunes, y da el nombre de la prueba que debe demostrar que funciona.
3. Un primer paso escribe esa prueba. Tiene que fallar con su proyecto tal como está.
4. Los pasos siguientes hacen que pase y ordenan el código. Underswell ejecuta las pruebas, cada vez dos veces.
   Si una prueba que antes funcionaba ahora falla, el cambio se detiene.
5. Usted lee el cambio completo en el navegador. Lo aprueba o lo rechaza.
6. Usted pulsa **Land**. El commit aprobado entra en su proyecto.

Que las comprobaciones pasen solo quiere decir eso: que pasaron. No significa que el cambio no tenga errores.
Léalo.

## Conozca a Bosun

**Usted duerme. Bosun mantiene el trabajo en marcha.**

Dígale a Bosun lo que quiere, con sus palabras. Él lo convierte en tareas pequeñas, las empieza una tras otra,
incorpora lo que quedó demostrado y se puede deshacer, y le pregunta solo lo que le toca decidir a usted. Su manera
de trabajar se cambia conversando con él, no llenando formularios.

[Conozca a Bosun](docs/es/bosun.md) · [Primeros pasos con Bosun](docs/es/first-steps-bosun.md)

Bosun es gratis y viene en las imágenes oficiales. Su código no está en este repositorio; lo que usted construya
desde aquí funciona sin él.

## Qué necesita

- Una computadora con Linux de 64 bits (x86_64), o con Windows 10 (22H2) o Windows 11 y WSL2, o una Mac con chip
  de Apple (macOS 13 o posterior).
- Docker. En Linux, Docker en modo sin root (en Windows y en la Mac lo deja listo el instalador).
- Git.
- 10 GiB libres en disco, o más si el proyecto es grande.
- Una cuenta propia en Claude o ChatGPT, o una clave de OpenCode. Lo que consumen los agentes lo paga usted a su proveedor.

## Instalación

En Linux:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install.sh | sh

En Windows, en una ventana normal de PowerShell:

    irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

En una Mac, en Terminal:

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

**¿Primera vez?** Siga [estos seis pasos](docs/es/first-steps-python.md#empiece-aquí-seis-pasos), de cero a su primera tarea con un
proyecto de ejemplo.

Si ya tiene un proyecto (en una Mac, en una ventana nueva de Terminal y con el proyecto dentro de su carpeta personal):

    underswell up
    underswell login claude
    underswell project add --open mi-proyecto /ruta/de/mi-proyecto

`underswell up` muestra una dirección: ábrala y elija su contraseña (en la terminal: `underswell enroll`).
Para usar ChatGPT, escriba `login codex`; para usar OpenCode con su clave, `login opencode`. La consola web viene
con la instalación, en `http://127.0.0.1:7421/app/`.

## Modo abierto

`project add --open` toma su carpeta tal como está. No hay que elegir lenguaje ni escribir configuración.
Antes de usarlo, tenga en cuenta:

- Su código se envía al proveedor que haya conectado.
- Se usan las claves y contraseñas que estén en los archivos del proyecto.
- Los contenedores del proyecto no pueden llegar a los servidores externos que nombre su configuración. Con
  `--real-services` sí llegan, y lo que un agente haga allí es real.
- Si la carpeta no tiene un repositorio Git, Underswell crea uno con un primer commit.
- Cuando el trabajo de un agente pasa, Underswell puede guardarlo en un commit en su repositorio, en la rama
  que usted agregó.
- Puede que el agente no logre hacer funcionar su proyecto. En ese caso le dice qué falló o le hace preguntas.

## Lo que todavía no hace

- No funciona directamente en Windows ni en macOS. En Windows funciona con WSL2 y en una Mac dentro de un Linux
  propio. La Mac es nueva y se ha probado en una sola máquina. No se admiten las Mac con chip de Intel ni otras
  computadoras ARM.
- Solo hay un proyecto activo a la vez.
- Las versiones no están firmadas. Las descargas se verifican por SHA-256 y las imágenes por su huella (digest).
- Las copias de seguridad quedan en la misma máquina.
- Después de actualizar solo se puede volver una versión atrás.

## Licencia

Underswell tiene el **código fuente disponible** (source available) bajo la Elastic License 2.0. Puede usarlo y
adaptarlo para su propio trabajo. Para ofrecerlo a otros como servicio alojado o administrado se necesita un
permiso aparte. Los términos exactos están en [LICENSE](LICENSE).

La consola web y Bosun son gratis y cerrados; cada uno tiene su propia licencia corta
([BOSUN-LICENSE.txt](BOSUN-LICENSE.txt); la de la consola va con cada versión).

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

Contacto: hi@underswell.ai
