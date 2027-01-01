# Underswell en Windows

[English](../en/windows.md)

Instalará Underswell desde PowerShell y trabajará en el navegador. El subsistema de Windows para Linux
(WSL) se encarga de ejecutar Linux. Puede empezar con un solo comando aunque nunca haya usado Linux.

## Qué necesita

- Windows 11, o Windows 10 versión 22H2, en una computadora Intel o AMD de 64 bits.
- 8 GB de memoria (mejor 16 GB) y 20 GB libres en el disco.
- Permiso para instalar programas: Windows pide un administrador una vez.
- Una cuenta de Claude o de ChatGPT, una clave de OpenCode o una cuenta de GitHub Copilot.

## 1. Instalar

1. Abra el menú Inicio, escriba **PowerShell** y abra **Windows PowerShell**. Una ventana normal, no "como administrador".
2. Pegue esta línea y pulse Enter:

       irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

3. Si la computadora todavía no tiene WSL, Windows le pide permiso. Responda que **Sí**. Cuando termine, **reinicie la computadora**, abra PowerShell otra vez y pegue de nuevo la misma línea.
4. Espere hasta leer `underswell: installed`. La primera vez tarda de 10 a 20 minutos, casi todo en descargas.

Si algo se detiene, lea las últimas líneas y pegue otra vez la misma línea: lo que ya está hecho se conserva.

## 2. Su contraseña y su proveedor

En la misma ventana:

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

Un solo comando lo agrega, con la ruta completa de su carpeta entre comillas:

    underswell project add --open shop "C:\Users\you\projects\shop"

La carpeta puede estar en un disco fijo que Ubuntu muestre bajo `/mnt`, como C: o D:. Si está en una memoria USB o en una unidad de red, cópiela antes a C:. Su ruta no puede contener una coma ni ninguno de estos signos: $ & % ^ !. Si todavía no es un repositorio de Git, se crea uno con un primer commit. Si está dentro de un repositorio de Git, indique la carpeta principal de ese repositorio (la que contiene `.git`).

Cuando aparezca `>`, ya no está en PowerShell: lo que escriba le llega al agente. Lea las líneas de arriba. Si es una pregunta, escriba la respuesta. Si es un error, escriba qué probar, o una línea vacía para parar. Una línea que empieza con `registered:` dice que el proyecto ya está: escriba lo que quiere que se haga. Una línea vacía termina; para seguir más tarde escriba `underswell project open shop`.

## 4. La consola

Abra el enlace **Underswell** del escritorio, o la dirección que el instalador mostró al final, normalmente http://127.0.0.1:7421/app/ (termina en `/console/sign-in` si la versión no trajo consola). Escriba `127.0.0.1`, no `localhost`. El usuario es `underswell`, con la contraseña del paso 2.

## Conviene saber

- Para actualizar, ejecute otra vez la línea del paso 1. Coloca la versión nueva al lado de la suya y, al final,
  dice qué escribir: `underswell upgrade VERSION`.
- Cuando ya tenga la 0.60, basta con `underswell upgrade` para pasar a la versión más nueva.
- Después de reiniciar, entre a Windows y espere unos dos minutos: Underswell vuelve solo.
- Funciona mientras la sesión de Windows esté abierta.
- Cada vez que se ejecuta, el instalador vuelve a escribir sus archivos: los cambios que usted les haga se pierden.
- Vive en un Ubuntu propio llamado Underswell. Si usted tiene otro Ubuntu, no se toca. Si ya tiene uno con ese nombre, el instalador se detiene y lo deja como está.
- Los proyectos grandes van más rápido dentro de Linux: abra `\\wsl.localhost\Underswell\home\underswell` en el Explorador, guarde allí el proyecto y agréguelo con su ruta completa: `underswell project add --open shop "\\wsl.localhost\Underswell\home\underswell\shop"`
- WSL usa de forma predeterminada hasta la mitad de la memoria. Para cambiarlo: https://learn.microsoft.com/windows/wsl/wsl-config

## Si algo no funciona

| Lo que ve | Qué hacer |
|---|---|
| Ubuntu could not be installed; virtualization | Reinicie la computadora. Si vuelve a decirlo, active la virtualización en el BIOS (Intel VT-x, AMD SVM). |
| WSL es demasiado antiguo, o el instalador vuelve a pedir WSL después de reiniciar | Ejecute `wsl --update` en PowerShell y después la línea del paso 1. |
| El puerto está en uso, en la primera instalación | Ejecute `wsl -d Underswell -u underswell --exec bash -lc "underswell port 7431"` y después la línea del paso 1. |
| Un programa de Windows escucha en el puerto | Cierre ese programa y ejecute la línea del paso 1. A un Underswell ya instalado se le puede cambiar el puerto: vea debajo de esta tabla. |
| No se reconoce `underswell` | Cierre PowerShell y ábralo otra vez. |
| La página no abre | Escriba `underswell up` en PowerShell y lea lo que dice. |
| 403 Forbidden | Escriba `127.0.0.1` en la dirección, no `localhost`. |

Para cambiar el puerto de un Underswell instalado (7431 es un ejemplo), pegue estas dos líneas. La segunda, la del paso 1, además renueva el enlace del escritorio.

    wsl -d Underswell -u underswell --exec bash -lc "underswell down && docker ps -aq --filter label=com.docker.compose.project=uwinstall | xargs -r docker rm && underswell port 7431 && underswell up"
    irm https://github.com/Underswell/underswell/releases/latest/download/install-windows.ps1 | iex

## Quitarlo

Esto quita Underswell **con los proyectos, tareas y sesiones que guarda dentro**. Sus carpetas del disco de Windows se quedan. Pegue el bloque completo: quita solo lo que hizo este instalador y dice lo que deja. Mientras quede un Ubuntu llamado Underswell, no quita ningún archivo suyo ni del instalador.

    & {
    $dir = "$env:LOCALAPPDATA\Underswell"
    function Ours($f, $mark) { (Test-Path -LiteralPath $f -PathType Leaf) -and [IO.File]::ReadAllText($f).Contains($mark) }
    function Distro { try {
      $r = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Software\Microsoft\Windows\CurrentVersion\Lxss')
      if ($r) { foreach ($k in $r.GetSubKeyNames() -match '^\{[0-9a-f-]{36}\}$') {
        $n = $r.OpenSubKey($k).GetValue('DistributionName'); if ($null -eq $n) { throw "no name in $k" }
        if ($n -eq 'Underswell') { $k } } }
    } catch { throw "nothing more removed, the Linux list is unread: $_" } }
    $id = Distro; $task = $null
    try { $task = Get-ScheduledTask -TaskName "Underswell ($env:USERNAME)" -TaskPath '\' -ErrorAction Stop } catch { if ($_.FullyQualifiedErrorId -notlike 'CmdletizationQuery_NotFound*') { 'kept: all; Windows could not say whether the task is there. Paste the block again.'; return } }
    if ($task) { $a = @($task.Actions); if ($a.Count -eq 1 -and $a[0].Execute -eq 'conhost.exe' -and $a[0].Arguments -ceq '--headless wsl.exe -d Underswell -u underswell --exec sleep infinity') { $task | Unregister-ScheduledTask -Confirm:$false } else { "kept: the task $($task.TaskName) is not ours" } }
    if ($id -and (Ours "$dir\ubuntu.txt" 'The Ubuntu named Underswell was made by the Underswell installer.') -and (Ours "$dir\ubuntu.txt" $id)) { wsl --unregister Underswell }
    if (Distro) { "kept: the Ubuntu Underswell is still there (its removal failed, or ubuntu.txt does not name it): nothing more was removed"; return }
    foreach ($f in "$dir\underswell.cmd", "$dir\ubuntu.txt", "$([Environment]::GetFolderPath('Desktop'))\Underswell.url") { $mark = if ($f -like '*.cmd') { '/usr/local/bin/underswell-from-windows' } else { 'made by the Underswell installer' }; if (Test-Path -LiteralPath $f) { if (Ours $f $mark) { Remove-Item -LiteralPath $f } else { "kept: $f is not ours" } } }
    if ((Test-Path $dir) -and -not (Get-ChildItem -Force $dir)) { Remove-Item $dir }
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    $old = $key.GetValue('Path', $null, 'DoNotExpandEnvironmentNames')
    $rest = "$old" -split ';' | Where-Object { $_ -ne $dir }
    if ($null -eq $old -and @($key.GetValueNames()) -contains 'Path') { "kept: your personal Path, it could not be read. Paste the block again." }
    elseif (Test-Path $dir) { "kept: $dir and its Path entry, it is not empty" } elseif ($null -ne $old) { $key.SetValue('Path', ($rest -join ';'), $key.GetValueKind('Path')) }
    $key.Close()
    }
