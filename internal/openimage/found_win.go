package openimage

import (
	"encoding/base64"
	"encoding/binary"
	"unicode/utf16"
)

const winHead = `$ProgressPreference='SilentlyContinue'
`

const winVersion = `try{$o=Get-CimInstance Win32_OperatingSystem -OperationTimeoutSec 5 -ErrorAction Stop
"version="+$o.Caption+" ("+$env:PROCESSOR_ARCHITECTURE+")"}catch{"cut=version"}
`

const winFound = winHead + winVersion + `function t($n,$a){$c=Get-Command $n -EA SilentlyContinue|Select-Object -First 1; if(-not $c){return}
$i=New-Object Diagnostics.ProcessStartInfo $c.Source,$a; $i.UseShellExecute=$false; $i.RedirectStandardOutput=$true; $i.RedirectStandardError=$true
try{$p=[Diagnostics.Process]::Start($i)
if($p.WaitForExit(5000) -and $p.ExitCode -eq 0){$l=[string]$p.StandardOutput.ReadLine(); "tool="+$l.Substring(0,[math]::Min($l.Length,300))}else{if(-not $p.HasExited){$p.Kill()}; "cut=$n"}}catch{"cut=$n"}}
try{"free_kb="+[math]::Floor((Get-PSDrive $env:SystemDrive.Substring(0,1) -ErrorAction Stop).Free/1024)}catch{"cut=free"}
t docker --version; t git --version; t go version; t node --version; t java --version; t dotnet --version; t python --version; t cargo --version
"uw-end"
`

// winCommand runs winFound, winVersionCommand only its version, from either of Windows' two shells.
func winCommand() string { return powershell(winFound) }

func winVersionCommand() string { return powershell(winHead + winVersion + "\"uw-end\"\n") }

func powershell(text string) string {
	b := []byte{}
	for _, u := range utf16.Encode([]rune(text)) {
		b = binary.LittleEndian.AppendUint16(b, u)
	}
	return "powershell -NoProfile -NonInteractive -EncodedCommand " + base64.StdEncoding.EncodeToString(b)
}
