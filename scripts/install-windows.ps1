# Installs Underswell on Windows 10 or 11 through WSL2, for the person who runs it. In PowerShell:
#   irm @URL@/install-windows.ps1 | iex
# It looks at each part first and makes what is missing: run it again after a restart, or after an error.
#   1. WSL (Microsoft's Linux for Windows). Windows asks for an administrator once and needs one restart.
#   2. an Ubuntu of its own, named Underswell. One of that name that this script did not make is not touched.
#   3. in it: Docker without root, by Docker's own guide, and Underswell by the release's install.sh.
#   4. a task at your sign-in that keeps it running, the command underswell, and a link on the desktop.
# It replaces no file and no task that is not its own. To remove everything: see docs/windows.md.
& {
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
$url = if ($env:UNDERSWELL_RELEASE_URL) { $env:UNDERSWELL_RELEASE_URL } else { '@URL@' }
$name = 'Underswell'
$dir = Join-Path $env:LOCALAPPDATA 'Underswell'
$sig = 'made by the Underswell installer'
function Say($text) { Write-Host "underswell: $text" }
function Stop-Here($text) { throw "underswell: STOP: $text" }
function Invoke-Wsl {   # asks wsl.exe something: answers its exit code and its lines
  $ErrorActionPreference = 'Continue'   # Windows PowerShell 5.1 would end at a warning of wsl.exe
  try { $lines = @(& wsl.exe @args 2>$null); @{ Code = $LASTEXITCODE; Lines = $lines } } catch { @{ Code = -1; Lines = @() } }
}
function Test-Ours($file, $mark) { (Test-Path -LiteralPath $file -PathType Leaf) -and [IO.File]::ReadAllText($file).Contains($mark) }
function Set-Ours($file, $text, $mark) {   # writes a file of ours; another one of that name stays
  if ((Test-Path -LiteralPath $file) -and -not (Test-Ours $file $mark)) { Stop-Here "$file is there and is not ours. Move it away, then run the same line again." }
  [IO.File]::WriteAllText($file, $text)
}
$utf8 = $env:WSL_UTF8
$env:WSL_UTF8 = '1'
$held = $false
try {

# one installation at a time: Windows frees this lock by itself when the process ends
try {
  $lock = New-Object Threading.Mutex($false, 'UnderswellInstaller')
  try { $held = $lock.WaitOne(0) } catch [Threading.AbandonedMutexException] { $held = $true }
} catch { Stop-Here "it could not be told whether another installation runs ($($_.Exception.Message)); nothing was changed. Close other PowerShell windows, then run the same line again." }
if (-not $held) { Stop-Here 'another installation is running; this one changed nothing. Wait until it ends, then run the same line again.' }

# 1. Windows and WSL
if ($url -notmatch '^(https://|file:///)[A-Za-z0-9._~:/%+-]+$') { Stop-Here "UNDERSWELL_RELEASE_URL must be a plain https:// address (or file:/// for a trial), not: $url" }
$build = [Environment]::OSVersion.Version.Build
if ($build -lt 19045 -or $env:PROCESSOR_ARCHITECTURE -ne 'AMD64') { Stop-Here "this needs Windows 10 22H2 or Windows 11 on a 64-bit Intel or AMD computer; this one is build $build, $env:PROCESSOR_ARCHITECTURE" }
$wsl = Invoke-Wsl --version
if ($wsl.Code -ne 0) {
  if (Test-Path -LiteralPath (Join-Path $env:ProgramFiles 'WSL\wsl.exe')) { Stop-Here "WSL is installed but does not answer (code $($wsl.Code)). Restart the computer and run: wsl --update   Then run the same line again." }
  Say 'WSL is not there. Windows asks for your permission now, and downloads it (some minutes).'
  try { $p = Start-Process wsl.exe -ArgumentList '--install --no-distribution' -Verb RunAs -Wait -PassThru } catch { Stop-Here "wsl --install could not be started (was the permission refused?): $($_.Exception.Message)" }
  if (@(0, 3010, 1641) -notcontains $p.ExitCode) { Stop-Here "wsl --install ended with $($p.ExitCode). Run in PowerShell as administrator: wsl --install --no-distribution" }
  Say 'WSL is installed. RESTART THE COMPUTER, then run the same line again.'
  Say 'If it asks for this again after the restart, run: wsl --update'
  return
}
if (-not (($wsl.Lines -join "`n") -match 'WSL[^\r\n]*?(\d+\.\d+\.\d+)')) { Stop-Here 'the version of WSL could not be read. Run: wsl --update   Then run the same line again.' }
if ([version]$Matches[1] -lt [version]'2.4.10') { Stop-Here "this WSL is $($Matches[1]) and 2.4.10 or newer is needed. Run: wsl --update   Then run the same line again." }

# 2. an Ubuntu of its own
function Get-Distro($left = 'nothing was changed.') {   # no Lxss key is no Ubuntu; a failed reading stops
  try {
    $lxss = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Software\Microsoft\Windows\CurrentVersion\Lxss')
    if ($lxss) { foreach ($k in $lxss.GetSubKeyNames() -match '^\{[0-9a-f-]{36}\}$') {
      $n = $lxss.OpenSubKey($k).GetValue('DistributionName')
      if ($null -eq $n) { throw "no name in $k" }
      if ($n -eq $name) { $k }
    } }
  } catch { Stop-Here "the list of Linux of Windows could not be read ($($_.Exception.Message)); $left Run the same line again." }
}
$made = Join-Path $dir 'ubuntu.txt'
$head = "The Ubuntu named $name was $sig.`r`n"
$id = Get-Distro
if ($id) {
  if ((Test-Ours $made $sig) -and (Test-Ours $made 'being made')) { Stop-Here "the Ubuntu named $name is not recorded as finished (cut, or finished and not recorded); nothing in it was changed. If it holds nothing of yours, remove it with: wsl --unregister $name (this deletes everything in it). Then run the same line again." }
  if (-not ((Test-Ours $made $sig) -and (Test-Ours $made $id))) { Stop-Here "an Ubuntu named $name is already there and this installer did not make it. It was not touched. Keep what you need from it (wsl --export $name FILE), then remove it with: wsl --unregister $name (this deletes everything in it). Then run the same line again." }
} else {
  if ((Test-Ours $made $sig) -and -not (Test-Ours $made 'being made')) {   # it names a finished Ubuntu
    $list = Invoke-Wsl -l --all -q
    $there = @($list.Lines | ForEach-Object { "$_".Trim() } | Where-Object { $_ })
    if ($list.Code -ne 0 -or -not $there -or $there -contains $name) { Stop-Here "$made names an Ubuntu that was not found, and WSL did not confirm that it is gone; nothing was changed. Run the same line again. If you removed the Ubuntu $name yourself, delete that file first." }
  }
  # written first: a creation that was cut is known the next time
  $null = New-Item -ItemType Directory -Force $dir
  Set-Ours $made "${head}being made`r`n" $sig
  Say 'downloading Ubuntu 24.04 (some minutes)'
  & wsl.exe --install -d Ubuntu-24.04 --name $name --no-launch | Out-Host
  $id = Get-Distro "the Ubuntu $name may be made and finished; $made says 'being made'."
  if ($LASTEXITCODE -ne 0 -or -not $id) {
    Stop-Here 'Ubuntu could not be installed. If WSL is older: wsl --update. If it speaks of virtualization: restart the computer; if it says it again, turn virtualization on in the BIOS (Intel VT-x or AMD SVM). Or, in an administrator PowerShell: wsl --install --no-distribution, then restart. Then run the same line again.'
  }
}
Set-Ours $made "$head$id`r`n" $sig
$list = Invoke-Wsl -l -v
if ($list.Code -ne 0) { Stop-Here "wsl -l -v ended with $($list.Code). Run: wsl --update   Then run the same line again." }
if (-not ($list.Lines -match "^\W*$name\s.*\s2\s*$")) { Stop-Here "the Ubuntu $name must run as WSL version 2. Run: wsl --set-version $name 2   Or in an admin PowerShell: wsl --install --no-distribution, then restart. Then run the same line again." }

# 3. Docker without root and Underswell, inside
function Invoke-Linux($user, $text) {   # runs a script inside; its lines are shown as they come; answers its exit code
  $ErrorActionPreference = 'Continue'
  $file = Join-Path $env:TEMP ('underswell-' + [guid]::NewGuid().ToString('N') + '.sh')
  [IO.File]::WriteAllText($file, $text.Replace("`r", ''), (New-Object Text.UTF8Encoding $false))
  try {
    # WSL opens the folder itself: a name with an accent would not come back whole through PowerShell
    & wsl.exe -d $name -u $user --cd $env:TEMP --exec bash -l "./$(Split-Path -Leaf $file)" | Out-Host
    $LASTEXITCODE
  } finally { Remove-Item -LiteralPath $file -Force }
}
$code = Invoke-Linux 'root' @'
set -eu
id underswell > /dev/null 2>&1 || useradd -m -s /bin/bash underswell
missing=
for p in ca-certificates curl git uidmap dbus-user-session docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin docker-ce-rootless-extras; do
  dpkg -s "$p" 2> /dev/null | grep -q '^Status: install ok installed$' || missing="$missing $p"
done
if [ -n "$missing" ]; then
  echo "installing Docker from docker.com (some minutes)"
  export DEBIAN_FRONTEND=noninteractive
  apt() { apt-get "$@" > /var/log/underswell-apt.log 2>&1 || { tail -n 5 /var/log/underswell-apt.log; exit 1; }; }
  dpkg --configure -a > /dev/null 2>&1 || true   # after a cut installation
  if ! command -v curl > /dev/null; then apt update; apt install -y ca-certificates curl; fi
  install -m 0755 -d /etc/apt/keyrings
  curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
  chmod a+r /etc/apt/keyrings/docker.asc
  . /etc/os-release
  echo "deb [arch=amd64 signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $VERSION_CODENAME stable" > /etc/apt/sources.list.d/docker.list
  apt update
  apt install -y $missing
fi
systemctl disable --now docker.service docker.socket > /dev/null 2>&1 || true
if curl -sf -m 5 --unix-socket /var/run/docker.sock http://localhost/_ping > /dev/null 2>&1; then
  echo "Docker Desktop shares its Docker with this Ubuntu. In Docker Desktop open Settings, Resources, WSL integration, switch off Underswell and press Apply & restart."
  exit 1
fi
loginctl enable-linger underswell
grep -q '^default=underswell$' /etc/wsl.conf || printf '\n[user]\ndefault=underswell\n' >> /etc/wsl.conf
cat > /etc/profile.d/underswell.sh <<'P'
if [ "$(id -un)" = underswell ]; then
  export XDG_RUNTIME_DIR="/run/user/$(id -u)" PATH="$HOME/.local/bin:$PATH"
  export DOCKER_HOST="unix://$XDG_RUNTIME_DIR/docker.sock"
  unset DOCKER_CONTEXT
fi
P
cat > /usr/local/bin/underswell-from-windows <<'P'
#!/bin/bash -l
# the command underswell of Windows: a word that is a path of Windows becomes the path in Linux
shopt -s nocasematch
a=()
for w in "$@"; do
  case "$w" in
    [a-z]:[\\/]*)
      if ! p=$(wslpath -u "$w") || [ -z "$p" ]; then
        echo "underswell: Linux cannot reach the path $w (is it on a local disk?): nothing was done" >&2
        exit 1
      fi
      w=$p;;
    \\\\wsl.localhost\\underswell\\* | \\\\'wsl$'\\underswell\\*) w=${w#\\\\*\\*\\}; w=/${w//\\//};;
    .\\* | ..\\*) w=${w//\\//};;
  esac
  a+=("$w")
done
exec underswell "${a[@]}"
P
chmod 0755 /usr/local/bin/underswell-from-windows
'@
if ($code -ne 0) { Stop-Here 'Docker could not be installed. Look at the lines above, then run the same line again.' }
# the user of /etc/wsl.conf counts from the next start on: the Explorer would write as root until then
# A restart ends what runs inside: never on a question that failed.
foreach ($try in 1, 2) {
  $who = Invoke-Wsl -d $name --cd / --exec id -un
  $user = if ($who.Code -eq 0 -and @($who.Lines).Count -eq 1) { "$($who.Lines[0])" } else { '' }
  # the line as it came, a name that useradd of Ubuntu takes
  $named = $user.Length -le 32 -and $user -cmatch '^(?!\.\.?\z|[0-9]+\z)[A-Za-z0-9_.][A-Za-z0-9_.-]*\$?\z'
  if ($named) { break }
}
if (-not $named) { Stop-Here "the Ubuntu $name did not say who its user is (code $($who.Code)), so it was not restarted; run the same line again." }
if ($user -cne 'underswell') {
  $t = Invoke-Wsl --terminate $name
  if ($t.Code -ne 0) { Say "warning: wsl --terminate $name ended with $($t.Code); until the computer is restarted, files made from the Explorer may belong to root" }
}
$linux = $url
if ($url -like 'file:///*') {
  $r = Invoke-Wsl -d $name -u root --cd / --exec wslpath -u $url.Substring(8)
  if ($r.Code -ne 0 -or -not $r.Lines) { Stop-Here "Linux cannot reach $url" }
  $linux = 'file://' + $r.Lines[0].Trim()
}
$code = Invoke-Linux 'underswell' (@'
set -euo pipefail
for i in $(seq 1 30); do [ -S "$XDG_RUNTIME_DIR/bus" ] && break; sleep 1; done
systemctl --user is-enabled docker > /dev/null 2>&1 || dockerd-rootless-setuptool.sh install > "$HOME/.docker-setup.log" 2>&1 || { tail -n 8 "$HOME/.docker-setup.log"; exit 1; }
systemctl --user start docker
curl -fsSL --proto '=https,file' --proto-redir '=https' "@FROM@/install.sh" -o "$HOME/.underswell-install.sh"
# an installed command is not replaced: the end says how to switch to this release
UNDERSWELL_RELEASE_URL="@FROM@" sh "$HOME/.underswell-install.sh" | sed '/^next: underswell upgrade /d'
underswell up
'@.Replace('@FROM@', $linux))
if ($code -ne 0) {
  Say "If the lines above say that the port is in use, choose another first: wsl -d $name -u underswell --exec bash -lc `"underswell port 7431`""
  Stop-Here 'Underswell did not start. Look at the lines above, then run the same line again.'
}
$r = Invoke-Wsl -d $name -u underswell --cd / --exec bash -lc 'underswell port'
if ($r.Code -ne 0 -or -not (($r.Lines -join "`n") -match 'port: (\d+)')) { Stop-Here 'the port of the console could not be read. Run the same line again.' }
$port = $Matches[1]
$page = "http://127.0.0.1:$port/console/sign-in"
$r = Invoke-Wsl -d $name -u underswell --cd / --exec bash -lc 'underswell console'
if (($r.Lines -join "`n") -match '(?m)^console: sha256:') { $page = "http://127.0.0.1:$port/app/" }
$r = Invoke-Wsl -d $name -u underswell --cd / --exec bash -lc 'underswell status'
if ($r.Code -ne 0) { Stop-Here "Underswell runs, but its state could not be read: $($r.Lines -join ' ') Run the same line again." }
$new = [bool]($r.Lines -ceq 'project: none; next: underswell project add [NAME] FOLDER')   # no console yet

# 4. what Windows needs: the task at the sign-in, the command, the link
$me = [Security.Principal.WindowsIdentity]::GetCurrent().Name
$taskName = "Underswell ($env:USERNAME)"
$run = "--headless wsl.exe -d $name -u underswell --exec sleep infinity"
$old = $null   # none only when Windows says that it is not found
try { $old = Get-ScheduledTask -TaskName $taskName -TaskPath '\' -ErrorAction Stop }
catch { if ($_.FullyQualifiedErrorId -notlike 'CmdletizationQuery_NotFound*') { Stop-Here "Windows could not say whether the scheduled task $taskName is there ($($_.Exception.Message)); it was not touched. Run the same line again." } }
if ($old -and -not (@($old.Actions).Count -eq 1 -and @($old.Actions)[0].Execute -eq 'conhost.exe' -and @($old.Actions)[0].Arguments -ceq $run)) { Stop-Here "a scheduled task named $taskName is there and is not ours. Rename or remove it, then run the same line again." }
$task = @{
  Action    = New-ScheduledTaskAction -Execute 'conhost.exe' -Argument $run
  Trigger   = New-ScheduledTaskTrigger -AtLogOn -User $me
  Principal = New-ScheduledTaskPrincipal -UserId $me -LogonType Interactive -RunLevel Limited
  Settings  = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -RestartCount 3 -RestartInterval (New-TimeSpan -Minutes 1)
}
$null = Register-ScheduledTask -TaskName $taskName -TaskPath '\' @task -Force
Start-ScheduledTask -TaskName $taskName -TaskPath '\'
$null = New-Item -ItemType Directory -Force $dir
$cmd = Join-Path $dir 'underswell.cmd'
Set-Ours $cmd "@echo off`r`nwsl.exe -d $name -u underswell --exec /usr/local/bin/underswell-from-windows %*`r`n" '/usr/local/bin/underswell-from-windows'
# the registry's own value: GetEnvironmentVariable would expand %VARIABLES% and write them back expanded
$key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
$path = $key.GetValue('Path', $null, 'DoNotExpandEnvironmentNames')
if ($null -eq $path -and @($key.GetValueNames()) -contains 'Path') { Stop-Here "your personal Path is there but could not be read; it was not touched. Underswell runs, and its task and the command underswell are made. Run the same line again." }
$path = [string]$path
if (($path -split ';') -notcontains $dir) {
  $kind = if (@($key.GetValueNames()) -contains 'Path') { $key.GetValueKind('Path') } else { 'ExpandString' }
  $key.SetValue('Path', ($path.TrimEnd(';') + ';' + $dir).TrimStart(';'), $kind)
  # removing a variable that cannot be there tells Windows to read the variables again
  [Environment]::SetEnvironmentVariable('UNDERSWELL_' + [guid]::NewGuid().ToString('N'), $null, 'User')
}
$key.Close()
if (($env:Path -split ';') -notcontains $dir) { $env:Path += ";$dir" }
$found = Get-Command underswell -ErrorAction SilentlyContinue
if ($found -and $found.Source -ne $cmd) { Say "warning: another underswell comes first in this window: $($found.CommandType) $($found.Source)" }
$answered = $false
if ($new) { Start-Sleep -Seconds 5 } else { Say 'waiting for the console to answer' }
foreach ($i in 1..30) {
  try {
    if ($new) {   # no page yet: Windows must reach the port all the same
      $tcp = New-Object Net.Sockets.TcpClient
      try { $answered = $tcp.ConnectAsync('127.0.0.1', [int]$port).Wait(2000) -and $tcp.Connected } finally { $tcp.Close() }
    } else { $answered = (Invoke-WebRequest -UseBasicParsing -TimeoutSec 2 -Uri $page).StatusCode -eq 200 }
  } catch { }
  if ($answered) { break }
  Start-Sleep -Seconds 2
}
# in WSL's usual networking wslrelay or wslhost holds the port for Linux; another name is another program
$other = @()
try { $other = @(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue | Where-Object { @('127.0.0.1', '0.0.0.0') -contains $_.LocalAddress } | ForEach-Object {
    $n = (Get-Process -Id $_.OwningProcess -ErrorAction SilentlyContinue).ProcessName
    if ($n -notmatch '^wsl(relay|host)?$') { "$n (process $($_.OwningProcess))" }
  }) } catch { }
if ($other) { Stop-Here "the program $($other[0]) of Windows listens on port ${port}: close it, then run the same line again" }
if (-not $answered) { Stop-Here "Underswell runs, but Windows gets no answer from $page. Restart the computer, then run the same line again. If it says it again, look in $env:USERPROFILE\.wslconfig: localhostForwarding must not be false." }
$link = Join-Path ([Environment]::GetFolderPath('Desktop')) 'Underswell.url'
Set-Ours $link "; $sig`r`n[InternetShortcut]`r`nURL=$page`r`n" $sig
if ((Get-ScheduledTask -TaskName $taskName -TaskPath '\').State -ne 'Running') { Stop-Here "the task $taskName does not stay running. Look at it in the Task Scheduler, then run the same line again." }
Say 'installed. Next, in this window or a new one:'
Write-Host '  underswell up'
Say 'then open in your browser the address that it shows last: the page goes with you, step by step, through your password, your provider and your project'
Say "later open the link Underswell on the desktop, or $page"
# the release of the line is placed beside an installed one: only underswell upgrade switches to it
$r = Invoke-Wsl -d $name -u underswell --cd / --exec bash -lc 'grep ^version= ~/.underswell-install.sh; underswell version'
if ($r.Code -ne 0) { Stop-Here 'the version that runs could not be read. Run the same line again.' }
$text = $r.Lines -join "`n"
if ($text -match '(?m)^version="[^"]+"') {
  $line = $Matches[0].Split('"')[1]
  if ($text -match '(?m)^underswell (v\S+)' -and $Matches[1] -cne $line) {
    Say "Underswell still runs $($Matches[1]); to switch to $line, in this window or a new one type: underswell upgrade $line"
  }
}
} finally {
  if ($held) { $lock.ReleaseMutex() }
  $env:WSL_UTF8 = $utf8
}
}
