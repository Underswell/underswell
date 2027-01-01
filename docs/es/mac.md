# Underswell en una Mac con chip de Apple

[English](../en/mac.md)

Instalará Underswell con un comando en Terminal y trabajará en el navegador. El instalador prepara un
entorno Linux propio en su Mac. No hace falta tener experiencia con Linux.

> **La compatibilidad con Mac es reciente.** Hasta ahora hemos probado la instalación en una sola Mac.

## Qué necesita

- Una Mac con chip de Apple (M1 o posterior) y macOS 13 o posterior.
- 8 GB de memoria (mejor 16 GB) y 20 GB libres en el disco.
- Una cuenta de Claude o de ChatGPT, una clave de OpenCode o una cuenta de GitHub Copilot.

## 1. Instalar

1. Abra **Terminal** (pulse Comando y Espacio, escriba Terminal, pulse Enter).
2. Pegue esta línea y pulse Enter. No escriba `sudo`:

       curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

3. Espere hasta leer `underswell: installed`. La primera vez tarda un rato, casi todo en descargas.

Si algo se detiene, lea las últimas líneas y pegue otra vez la misma línea.

## 2. Su contraseña y su proveedor

Abra una ventana nueva de Terminal:

    underswell up

Abra en el navegador la dirección de la última línea y elija la contraseña de la cuenta `underswell`.
El enlace sirve una sola vez y caduca en una hora. Si necesita otro, vuelva a ejecutar `underswell up`.
La página le muestra los pasos que faltan y los comandos que debe ejecutar. También puede crear la cuenta
desde la terminal con `underswell enroll`.

Elija el comando de inicio de sesión de su proveedor. Para Claude, ejecute el siguiente.

    underswell login claude

Para ChatGPT, ejecute `underswell login codex`. Para OpenCode, ejecute `underswell login opencode`.
Para GitHub Copilot, ejecute `underswell login copilot`: le pide pegar un token. Vea
[GitHub Copilot](install.md#github-copilot).
Abra en el navegador la dirección que muestra `login` y siga las instrucciones.

## 3. Su proyecto

Su carpeta tiene que estar dentro de su carpeta personal:

    underswell project add --open shop "$HOME/projects/shop"

Si macOS pregunta si un programa puede leer sus archivos, permítalo. Para una carpeta fuera de la personal, por
ejemplo en otro disco, compártala antes (la máquina se reinicia):

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh -s -- --folder /Volumes/work

## 4. La consola

Abra la dirección que el instalador mostró al final, normalmente http://127.0.0.1:7421/app/ (termina en
`/console/sign-in` si la versión no trajo consola). El usuario
es `underswell`, con la contraseña del paso 2.

## Conviene saber

- Para actualizar, ejecute otra vez la línea del paso 1. Coloca la versión nueva al lado de la suya y, al final,
  dice qué escribir: `underswell upgrade VERSION`.
- Cuando ya tenga la 0.60, basta con `underswell upgrade` para pasar a la versión más nueva.
- Después de reiniciar, entre en su sesión y espere unos dos minutos: Underswell vuelve solo.
- En el disco habitual de la Mac `Case.txt` y `case.txt` son el mismo archivo: un proyecto con los dos muestra uno.

## Quitarlo

Esto quita Underswell **con los proyectos, tareas y sesiones que guarda dentro**. Sus carpetas se quedan.

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh -s -- --remove
