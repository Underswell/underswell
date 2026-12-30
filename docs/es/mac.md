# Underswell en una Mac con chip de Apple

[English](../en/mac.md)

La Mac es nueva: se ha probado en una sola máquina. Underswell funciona en ella dentro de un Linux propio. No hace
falta saber Linux: una línea lo instala, y se usa desde Terminal y desde el navegador.

## Qué necesita

- Una Mac con chip de Apple (M1 o posterior) y macOS 13 o posterior.
- 8 GB de memoria (mejor 16 GB) y 20 GB libres en el disco.
- Una cuenta de Claude o de ChatGPT, o una clave de OpenCode.

## 1. Instalar

1. Abra **Terminal** (pulse Comando y Espacio, escriba Terminal, pulse Enter).
2. Pegue esta línea y pulse Enter. No escriba `sudo`:

       curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh

3. Espere hasta leer `underswell: installed`. La primera vez tarda un rato, casi todo en descargas.

Si algo se detiene, lea las últimas líneas y pegue otra vez la misma línea.

## 2. Su contraseña y su proveedor

Abra una ventana nueva de Terminal:

    underswell up

Abra en el navegador la dirección que muestra al final y elija su contraseña. El usuario es `underswell`. Esa
dirección sirve una sola vez, durante una hora: `underswell up` da una nueva. La página muestra después los pasos que
faltan y sus comandos. Si prefiere la terminal, `underswell enroll` crea la cuenta.

Conecte su proveedor:

    underswell login claude

`login` muestra una dirección: ábrala en el navegador y siga los pasos. Para ChatGPT escriba
`underswell login codex`; para OpenCode, `underswell login opencode`.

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
- Después de reiniciar, entre en su sesión y espere unos dos minutos: Underswell vuelve solo.
- En el disco habitual de la Mac `Case.txt` y `case.txt` son el mismo archivo: un proyecto con los dos muestra uno.

## Quitarlo

Esto quita Underswell **con los proyectos, tareas y sesiones que guarda dentro**. Sus carpetas se quedan.

    curl -fsSL https://github.com/Underswell/underswell/releases/latest/download/install-mac.sh | sh -s -- --remove
