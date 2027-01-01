# Instalar Underswell en Linux

[English](../en/install.md)

En esta guía instalará Underswell, creará su cuenta y conectará un proveedor de IA. Una vez agregado el
proyecto, podrá [pedir el primer cambio](writing-a-task.md) desde el navegador.

Si usa [Windows](windows.md) o una [Mac](mac.md), siga la guía de instalación de su sistema.

## Antes de empezar

- Linux de 64 bits (x86_64).
- Docker Engine en modo sin root (rootless) para su cuenta, con el complemento compose 2.20 o más nuevo, el
  complemento buildx y el almacén de imágenes containerd (viene activado en una instalación nueva de Docker 29).
  Compruébelo:

      docker info --format '{{json .SecurityOptions}}'
      docker compose version
      docker buildx version

  El primero debe decir rootless. Guía: https://docs.docker.com/engine/security/rootless/
- git, curl, sha256sum y tar.
- 10 GiB libres en el disco donde Docker guarda sus datos, y el puerto 127.0.0.1:7421 libre.
- Una cuenta en Claude o ChatGPT, una clave de OpenCode o una cuenta de GitHub Copilot, y un navegador.
- Para que Underswell vuelva solo después de reiniciar, sin iniciar sesión:

      loginctl enable-linger "$USER"

## 1. Instalar el comando

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install.sh | sh

Descarga la versión por https, rechaza cualquier archivo cuyo SHA-256 no sea el de la lista, lo deja en
`~/.local/share/underswell/releases/VERSION/` y, si el comando no existía, crea el enlace
`~/.local/bin/underswell`. No necesita root. Si `~/.local/bin` no está en su PATH, agréguelo.

La comprobación SHA-256 demuestra que los archivos son los que lista la versión, no quién los hizo: todavía no
hay firma.

## 2. Arrancar

    underswell up

Revisa la máquina, descarga las imágenes y, en una máquina nueva, crea el almacenamiento, los secretos (en un
volumen de Docker) y la base de datos. Muestra una línea por cada comprobación. Puede ejecutarlo cuantas veces
quiera: no crea nada dos veces y conserva sus datos.

## 3. Su cuenta

Si aún no ha agregado un proyecto, busque la dirección que aparece en la última línea de `underswell up`.
Ábrala en el navegador y elija una contraseña de al menos 12 caracteres. Su usuario es `underswell`.
La página le guiará para conectar un proveedor y agregar el proyecto.

- **¿Caducó el enlace?** Solo funciona una vez y dura una hora. Ejecute de nuevo `underswell up` para obtener otro.
- **¿Prefiere usar la terminal?** Ejecute `underswell enroll` y escriba dos veces la contraseña nueva.
- **¿Ya tiene una cuenta?** Conserve su usuario y su contraseña. Deje vacío el campo TOTP al entrar.

La sesión caduca tras 24 horas de inactividad o al cabo de 7 días en total. Para terminarla antes, pulse
**Cerrar sesión**. Las demás personas pueden [entrar con su propia cuenta](people.md).

## 4. La consola web

Después de ejecutar `underswell up`, puede abrir `http://127.0.0.1:7421/app/` incluso antes de agregar un
proyecto. La consola viene con la instalación y tiene su propia licencia. El comando `underswell upgrade`
también actualiza la consola incluida. Ejecute `underswell console` sin argumentos para ver cuál está usando.

Una versión que no trae consola tiene una sencilla en inglés en `http://127.0.0.1:7421/console/sign-in`. Estas
guías muestran la consola web.

Para colocar usted otra compilación, descomprímala en una carpeta y use su huella. La que usted haya colocado se
queda al actualizar.

    underswell console /path/to/that/folder sha256:DIGEST
    underswell down
    underswell up

## 5. Su proveedor

Ejecute **uno o más** de estos comandos. Para ChatGPT, use `codex`.

    underswell login claude
    underswell login codex
    underswell login opencode
    underswell login copilot

La primera vez se descarga y se verifica el programa de línea de comandos del proveedor (tarda
unos minutos). Luego se abre el inicio de sesión del proveedor. Para Claude y ChatGPT muestra una dirección que usted
abre en el navegador. La sesión queda en un volumen de Docker en su máquina; Underswell nunca ve su contraseña.
OpenCode y GitHub Copilot piden en cambio una clave o un token, como se explica abajo.

`underswell login opencode` pide su clave de OpenCode: elija OpenCode en su lista y pegue allí la clave. Los
proyectos agregados con `--open` trabajan con él como con Claude o Codex. Para elegir el modelo de OpenCode, abra
en la consola web **Operaciones**, **Ver asignaciones**, ponga en cada rol el proveedor y el modelo
(`opencode/claude-sonnet-5-5`) y guarde.

### GitHub Copilot

`underswell login copilot` no abre una página de inicio de sesión. Le pide pegar un token en la terminal:

1. En GitHub, abra `github.com/settings/personal-access-tokens/new`. Necesita un token fine-grained de su cuenta
   personal.
2. **Resource owner:** su propia cuenta. Con una organización el permiso no aparece.
3. Abra la pestaña **Account**, elija **Add permissions** y después **Copilot Requests**. No agregue nada más.
4. Pegue el token y pulse Enter. No se muestra.

Después Underswell le hace a Copilot una pregunta corta, para comprobar el token. Cuesta una pequeña parte de un
crédito. El token queda en un volumen de Docker en su máquina.

- Un plan gratuito solo funciona con la elección automática (`copilot/auto`). Un modelo por su nombre requiere un
  plan de pago.
- En los planes personales GitHub puede entrenar con lo que usted envía, salvo que lo desactive: github.com,
  **Settings**, **Copilot**, **Features**.

### Varios proveedores

Todos los proveedores en los que usted inició sesión funcionan a la vez. Para elegir qué proveedor y modelo usa
cada rol, abra en la consola web **Operaciones**, **Ver asignaciones**. `underswell status` muestra cuáles están
conectados.

Después de un inicio de sesión cuya comprobación no pasó, `underswell upgrade` se detiene, no cambia nada y vuelve a pedir ese inicio de sesión.

### Su propia lista de modelos

En la consola web puede llevar su propia lista de modelos. Necesita un proyecto y un proveedor conectado.

- **Agregar un nombre.** Underswell primero le hace al proveedor una pregunta corta con ese modelo. El nombre se
  guarda solo si el modelo contesta. Esto gasta un poco de su plan.
- **Nombres.** Escriba el nombre completo. Los de OpenCode empiezan con `opencode/` y los de Copilot con `copilot/`.
  Palabras cortas como `auto` o `latest` se rechazan; la excepción es `copilot/auto`.
- **Administrar.** Puede ponerle un apodo a un modelo o quitarlo. Un modelo que está en uso no se puede quitar.

Cada proveedor tiene su propio modelo predeterminado.

## 6. Su proyecto

    underswell project add --open mi-proyecto /ruta/de/mi-proyecto

Underswell copia la carpeta en una imagen de Docker y un agente pone el proyecto a funcionar allí. Cuando haga
una pregunta, responda en el indicador `>` o con `underswell project say mi-proyecto "..."`. Una línea vacía
termina.

- `underswell project open NOMBRE` continúa el trabajo.
- `underswell project run NOMBRE` arranca el proyecto; `stop` lo detiene; `status` muestra su trabajo.
- `--real-services` permite que los contenedores del proyecto lleguen a los servidores externos que nombra su
  configuración. Sin esta opción quedan aislados de ellos.
- Se usan las claves que estén en los archivos del proyecto.

Siga con [Escribir una tarea](writing-a-task.md). Para que los comandos del proyecto se ejecuten en otra
computadora, vea [Preparar una máquina](prepare-a-machine.md).

## Un servidor sin pantalla

La consola solo escucha en el propio servidor. Desde su computadora:

    ssh -N -L 7421:127.0.0.1:7421 usuario@servidor

Después abra `http://127.0.0.1:7421/app/`. Escriba `127.0.0.1`, no `localhost`, y use el mismo número
en los dos lados.

Una segunda instalación en la misma computadora (otra cuenta) necesita otro puerto antes de su primer
`underswell up`: `underswell port 7431`.

## Estado, detener, sincronizar

    underswell status            qué está funcionando, los proveedores, los proyectos y el paso siguiente
    underswell down              detiene; no borra nada
    underswell up                arranca otra vez
    underswell project sync      trae a la copia de Underswell los commits de su carpeta
    underswell project deliver   lleva a mano a su carpeta un commit ya aceptado

El cambio que usted aprueba y acepta con Land llega solo a su carpeta, únicamente por avance rápido
(fast-forward). Si no es seguro (archivos cambiados, commits propios), no se toca nada y `underswell status`
muestra el comando que hay que ejecutar.

## Actualizar y volver atrás

Desde la 0.60, un solo comando actualiza a la última versión publicada:

    underswell upgrade

Busca la versión más nueva, la descarga, rechaza cualquier archivo cuyo SHA-256 no sea el de la lista y actualiza.
No pregunta antes de empezar. Si usted ya tiene la más nueva, lo dice. Ejecútelo con la cuenta que instaló
Underswell, no como root.

Para ir a una versión que usted elija, o para salir de la 0.59 o una anterior, ejecute el comando de instalación
de la versión nueva. Sustituya `VERSION` por la versión que quiere instalar, por ejemplo `v0.60.0`.
Ejecute la primera línea y revise el resultado antes de pasar a la segunda.

    underswell upgrade --check VERSION
    underswell upgrade VERSION

La comprobación solo descarga y construye lo necesario. La actualización concede hasta 540 segundos a la
tarea en curso para que termine. Luego detiene la aplicación, hace una copia de seguridad, actualiza la base
de datos, cambia el comando a la nueva versión y vuelve a arrancar. Si el proceso se detiene, siga las
instrucciones en pantalla. Para reanudar una actualización que se detuvo, ejecute `underswell upgrade` sin indicar la versión.

Para volver a la versión anterior, ejecute el siguiente comando.

    underswell rollback

**Si ya incorporó un commit con la versión nueva**, la operación se detiene. Con `rollback --after-landing`
se vuelve a la versión anterior y se pierde el registro de esa incorporación en la base de datos.
El commit permanece en su repositorio.

## Cuando algo se detiene

| Lo que ve | Qué hacer |
|---|---|
| STOP rootless: docker could not be run | Instale Docker Engine con su modo sin root. |
| STOP rootless: no daemon answers | `systemctl --user start docker` |
| STOP rootless: the daemon is not rootless | Configure Docker sin root, o borre la variable DOCKER_HOST. |
| STOP compose | Instale o actualice el complemento compose de Docker (2.20 o más nuevo). |
| STOP port | Cierre el programa que usa ese puerto (`ss -ltnp` lo muestra) o elija otro con `underswell port PUERTO`. |
| STOP disk | Libere espacio: hacen falta al menos 10 GiB. |
| warn linger | `loginctl enable-linger "$USER"` |
| no provider is connected | `underswell login claude`, `underswell login codex`, `underswell login opencode` o `underswell login copilot` |

## Quitarlo y empezar de cero

> **Esto borra la instalación y sus datos.** Su carpeta de trabajo se conserva.

Se eliminan la base de datos, la copia del proyecto que guarda Underswell y las sesiones de los proveedores.

Escriba el nombre de su proyecto en lugar de NAME y pegue el bloque completo, con los paréntesis. Primero muestra lo que
va a borrar y solo sigue si usted escribe `yes`. Se detiene en el primer comando que falle. Sus mensajes están en
inglés.

    (
      set -eo pipefail
      unset IFS
      trap '[ $? = 0 ] || echo "the clean start stopped at the command that failed: the rest was not removed; fix it and run the block again"' EXIT
      host=$(printenv DOCKER_HOST || true)
      [ -n "$host" ] || host="unix:///run/user/$(id -u)/docker.sock"
      unset DOCKER_CONTEXT
      export DOCKER_HOST="$host"
      state=$(printenv XDG_STATE_HOME || true)
      [ -n "$state" ] || state="$HOME/.local/state"
      list() {
        set -e
        docker ps -a --filter label=com.docker.compose.project=uwinstall --no-trunc --format '  container {{.ID}} {{.Names}}'
        docker ps -a --filter label=uw.role=open-job --filter status=exited --filter status=created --filter status=dead --no-trunc --format '  container {{.ID}} {{.Names}} (finished job)'
        have=" $(docker volume ls -q | tr '\n' ' ') "
        for volume in $(echo "uw-secrets uw-pgsecret uw-pgdata uw-backups uw-claude-session uw-codex-session
          uw-claude-session-2 uw-codex-session-2 uw-opencode-session uw-opencode-session-2
          uw-copilot-session uw-copilot-session-2
          uw-machines uw-source-secrets uw-project-NAME-repository uw-upgrades"); do
          case "$have" in *" $volume "*)
            made=$(docker volume inspect --format '{{.CreatedAt}}' "$volume")
            echo "  volume $volume (made $made)" ;;
          esac
        done
      }
      listed=$(list)
      echo "the clean start removes for good, on $DOCKER_HOST:"
      echo "$listed"
      echo "  the directory $state/underswell"
      echo "Everything in this list goes for good. A name that is not Underswell's must be looked at first."
      echo "To remove everything in the list, type yes and press Enter; anything else removes nothing."
      IFS= read -r answer < /dev/tty || answer=
      if [ "$answer" != yes ]; then
        echo "nothing was removed: the answer was not yes, or there is no terminal to ask at"
        exit 0
      fi
      again=$(list)
      if [ "$again" != "$listed" ]; then
        echo "nothing was removed: something changed meanwhile; run the block again"
        exit 0
      fi
      underswell down
      echo "$listed" | awk '$1 == "container" { print $2 }' | xargs -r docker rm
      echo "$listed" | awk '$1 == "volume" { print $2 }' | xargs -r docker volume rm -f
      rm -rf "$state/underswell"
      echo "done: the containers of Underswell itself, the volumes named in this block and $state/underswell are removed; still there:"
      docker ps -a --filter name=uw- --format "container {{.Names}}"
      docker volume ls --filter name=uw- --format "volume {{.Name}}"
      echo "to remove one that is yours: docker -H $DOCKER_HOST rm -f NAME, or docker -H $DOCKER_HOST volume rm NAME"
    )

Las imágenes y los contenedores de sus proyectos quedan hasta que usted los borre. Véalos y borre solo los suyos:

    docker ps -a --filter label=uw.role=open
    docker image ls --filter label=uw.open.project

Si agrega otra vez un proyecto desde la misma carpeta, puede continuar desde su imagen, con la conversación incluida.
Para empezar de cero, borre antes todas las imágenes de ese proyecto.

El bloque también conserva las copias de las claves de máquinas (`uw-open-on-...`); su última lista las muestra. Los
archivos del programa están en `~/.local/share/underswell/`, y `~/.local/bin/underswell` apunta allí.

## Límites

Linux de 64 bits (x86_64; en Windows con WSL2) y Mac con chip de Apple, donde funciona dentro de un Linux propio:
la Mac es nueva y se ha probado en una sola máquina. No se admiten las Mac con chip de Intel ni otras computadoras
ARM. Un solo proyecto activo a la vez. Solo se puede volver una versión atrás. Todavía no hay firma. Las copias de
seguridad quedan en la misma máquina.
