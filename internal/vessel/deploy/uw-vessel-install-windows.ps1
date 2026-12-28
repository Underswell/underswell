#Requires -RunAsAdministrator
<#
.SYNOPSIS
Installs one UW Vessel runner slot on Windows.

.DESCRIPTION
Run elevated with names and paths only; no secret is ever passed on the command line, in the
environment or written to output.

Before any write it validates the settings, NTFS, the binary, unused user and service names, the
protected token input file and that no root exists yet. It then creates, and keeps:
  - a fresh non-administrator service user (service logon, primary token and quota rights) and a
    fresh distinct non-administrator job user (batch logon right), each with an in-process random
    password;
  - InstallRoot (the exact binary, runner-config.json and the protected job-credential directory);
  - CredentialRoot (the runner token as runner-token), the service's CREDENTIALS_DIRECTORY;
  - DataRoot with state (service only), workspace and cache (job writes);
  - the native service "<InstallRoot>\uw-vessel.exe service -config <InstallRoot>\runner-config.json"
    logging on as the service user, registered directly with the service control manager.
Nothing is deleted, reset, reused or rolled back: on failure every owned object created so far is
kept and named on standard error. A new installation needs fresh names and roots.
#>
[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)][string]$ServiceName,
    [Parameter(Mandatory = $true)][string]$ServiceUser,
    [Parameter(Mandatory = $true)][string]$JobUser,
    [Parameter(Mandatory = $true)][string]$BinaryPath,
    [Parameter(Mandatory = $true)][string]$InstallRoot,
    [Parameter(Mandatory = $true)][string]$CredentialRoot,
    [Parameter(Mandatory = $true)][string]$SettingsFile,
    [Parameter(Mandatory = $true)][string]$TokenFile
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$SystemSid = New-Object System.Security.Principal.SecurityIdentifier('S-1-5-18')
$AdminsSid = New-Object System.Security.Principal.SecurityIdentifier('S-1-5-32-544')
$owned = New-Object 'System.Collections.Generic.List[string]'

function Assert-Name([string]$what, [string]$name, [int]$max) {
    if ($name -cnotmatch ('^[A-Za-z0-9][A-Za-z0-9_-]{0,' + ($max - 1) + '}$')) {
        throw "$what '$name' must be 1 to $max letters, digits, '-' or '_'"
    }
}

function Get-CheckedPath([string]$what, [string]$path) {
    if ([string]::IsNullOrWhiteSpace($path) -or -not [System.IO.Path]::IsPathRooted($path)) {
        throw "$what must be an absolute path: '$path'"
    }
    $full = [System.IO.Path]::GetFullPath($path).TrimEnd('\')
    if ($full -ne $path.TrimEnd('\')) {
        throw "$what must be a normalized absolute path: '$path'"
    }
    $full
}

function Test-Under([string]$path, [string]$root) {
    $path.StartsWith($root.TrimEnd('\') + '\', [System.StringComparison]::OrdinalIgnoreCase)
}

function Assert-Ntfs([string]$what, [string]$path) {
    $root = [System.IO.Path]::GetPathRoot($path)
    if ($root -notmatch '^[A-Za-z]:\\$') {
        throw "$what $path is not on a local drive letter"
    }
    $format = (New-Object System.IO.DriveInfo($root)).DriveFormat
    if ($format -cne 'NTFS') {
        throw "$what $path is on $format, want NTFS"
    }
}

function Assert-PlainItem([string]$what, [string]$path) {
    $item = Get-Item -LiteralPath $path -Force
    if ($item.Attributes -band [System.IO.FileAttributes]::ReparsePoint) {
        throw "$what $path is a reparse point"
    }
}

function Assert-FreshRoot([string]$what, [string]$path) {
    if (Test-Path -LiteralPath $path) {
        throw "$what $path already exists; refusing to write into or reuse it"
    }
    $parent = [System.IO.Path]::GetDirectoryName($path)
    if ([string]::IsNullOrEmpty($parent) -or -not (Test-Path -LiteralPath $parent -PathType Container)) {
        throw "$what parent '$parent' is not an existing directory"
    }
    Assert-PlainItem "$what parent" $parent
    Assert-Ntfs $what $parent
}

# Only SYSTEM and Administrators may be allowed any access.
function Assert-AdminOnlyAcl([string]$what, [string]$path) {
    $acl = Get-Acl -LiteralPath $path
    $rules = @($acl.GetAccessRules($true, $true, [System.Security.Principal.SecurityIdentifier]))
    if ($rules.Count -eq 0) {
        throw "$what $path has no access rules"
    }
    foreach ($rule in $rules) {
        $sid = $rule.IdentityReference.Value
        if ($rule.AccessControlType -eq 'Allow' -and $sid -ne $SystemSid.Value -and $sid -ne $AdminsSid.Value) {
            throw "$what $path allows $sid; only SYSTEM and Administrators may have access"
        }
    }
    $acl
}

function Get-Setting($object, [string]$name) {
    $property = $object.PSObject.Properties[$name]
    if ($null -eq $property -or $null -eq $property.Value -or ($property.Value -is [string] -and $property.Value -eq '')) {
        throw "settings lack $name"
    }
    $property.Value
}

function Get-SidBytes([System.Security.Principal.SecurityIdentifier]$sid) {
    $bytes = [byte[]]::new($sid.BinaryLength)
    $sid.GetBinaryForm($bytes, 0)
    , $bytes
}

# Random characters from the in-process cryptographic generator, unbiased, with every class present.
function New-RandomChars([int]$count) {
    $alphabet = 'ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789!%*+-.:=?@_~'
    $limit = 256 - (256 % $alphabet.Length)
    $one = [byte[]]::new(1)
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try {
        while ($true) {
            $chars = [char[]]::new($count)
            $i = 0
            while ($i -lt $count) {
                $rng.GetBytes($one)
                if ($one[0] -lt $limit) {
                    $chars[$i] = $alphabet[$one[0] % $alphabet.Length]
                    $i++
                }
            }
            $upper = $lower = $digit = $symbol = $false
            foreach ($c in $chars) {
                if ([char]::IsUpper($c)) { $upper = $true }
                elseif ([char]::IsLower($c)) { $lower = $true }
                elseif ([char]::IsDigit($c)) { $digit = $true }
                else { $symbol = $true }
            }
            if ($upper -and $lower -and $digit -and $symbol) {
                return , $chars
            }
            [Array]::Clear($chars, 0, $chars.Length)
        }
    }
    finally {
        $one[0] = 0
        $rng.Dispose()
    }
}

function ConvertTo-SecureChars([char[]]$chars) {
    $secure = New-Object System.Security.SecureString
    foreach ($c in $chars) {
        $secure.AppendChar($c)
    }
    $secure.MakeReadOnly()
    $secure
}

# The job credential: UTF-8 JSON naming the job user and SID, its Password the UTF-16 code units of the
# password followed by exactly one NUL, as winjob.ReadJobToken and LogonJobToken consume it.
function ConvertTo-CredentialJson([string]$user, [string]$sid, [int[]]$units) {
    $credential = [ordered]@{
        User = $user
        SID = $sid
        Password = $units
    }
    ConvertTo-Json -InputObject $credential -Compress -Depth 3
}

# A fresh directory created with a protected DACL in one call: SYSTEM and Administrators full control
# plus the given grants, inherited by everything below. It fails if the path exists.
function New-FreshDirectory([string]$path, [hashtable[]]$grants) {
    $security = New-Object System.Security.AccessControl.DirectorySecurity
    $security.SetAccessRuleProtection($true, $false)
    $inherit = [System.Security.AccessControl.InheritanceFlags]'ContainerInherit, ObjectInherit'
    $all = @(@{ Sid = $SystemSid; Rights = 'FullControl' }, @{ Sid = $AdminsSid; Rights = 'FullControl' }) + $grants
    foreach ($grant in $all) {
        $rule = New-Object System.Security.AccessControl.FileSystemAccessRule(
            $grant.Sid,
            [System.Security.AccessControl.FileSystemRights]$grant.Rights,
            $inherit,
            [System.Security.AccessControl.PropagationFlags]::None,
            [System.Security.AccessControl.AccessControlType]::Allow)
        $security.AddAccessRule($rule)
    }
    [UwVesselInstallNative]::CreateFreshDirectory($path, $security.GetSecurityDescriptorBinaryForm())
    $owned.Add("directory $path")
    $acl = Get-Acl -LiteralPath $path
    if (-not $acl.AreAccessRulesProtected) {
        throw "${path}: DACL is not protected"
    }
    $want = @($all | ForEach-Object { $_.Sid.Value })
    foreach ($rule in $acl.GetAccessRules($true, $true, [System.Security.Principal.SecurityIdentifier])) {
        if ($rule.IsInherited -or ($rule.AccessControlType -eq 'Allow' -and $want -notcontains $rule.IdentityReference.Value)) {
            throw "${path}: unexpected access rule for $($rule.IdentityReference.Value)"
        }
    }
}

# A fresh file inheriting its directory's DACL; it fails if the path exists.
function New-FreshFile([string]$path, [byte[]]$bytes) {
    $stream = [System.IO.File]::Open($path, [System.IO.FileMode]::CreateNew, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
    $owned.Add("file $path")
    try {
        $stream.Write($bytes, 0, $bytes.Length)
        $stream.Flush($true)
    }
    finally {
        $stream.Dispose()
    }
}

function Copy-FreshFile([string]$source, [string]$destination) {
    $reader = [System.IO.File]::Open($source, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, [System.IO.FileShare]::Read)
    try {
        $writer = [System.IO.File]::Open($destination, [System.IO.FileMode]::CreateNew, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
        $owned.Add("file $destination")
        try {
            $reader.CopyTo($writer)
            $writer.Flush($true)
        }
        finally {
            $writer.Dispose()
        }
    }
    finally {
        $reader.Dispose()
    }
}

# ---- Validation: nothing below writes until every check has passed. ----

Assert-Name 'ServiceName' $ServiceName 64
Assert-Name 'ServiceUser' $ServiceUser 20
Assert-Name 'JobUser' $JobUser 20
if ($ServiceUser -eq $JobUser) {
    throw 'ServiceUser and JobUser must be distinct accounts'
}
foreach ($name in @($ServiceUser, $JobUser)) {
    if ($null -ne (Get-LocalUser -Name $name -ErrorAction SilentlyContinue)) {
        throw "local user $name already exists; refusing to reuse it"
    }
    if ($null -ne (Get-LocalGroup -Name $name -ErrorAction SilentlyContinue)) {
        throw "local group $name already exists; refusing the name"
    }
}
if ($null -ne (Get-Service -Name $ServiceName -ErrorAction SilentlyContinue) -or
    (Test-Path -LiteralPath "HKLM:\SYSTEM\CurrentControlSet\Services\$ServiceName")) {
    throw "service $ServiceName already exists; refusing to reuse it"
}

$BinaryPath = Get-CheckedPath 'BinaryPath' $BinaryPath
$InstallRoot = Get-CheckedPath 'InstallRoot' $InstallRoot
$CredentialRoot = Get-CheckedPath 'CredentialRoot' $CredentialRoot
$SettingsFile = Get-CheckedPath 'SettingsFile' $SettingsFile
$TokenFile = Get-CheckedPath 'TokenFile' $TokenFile

if (-not (Test-Path -LiteralPath $BinaryPath -PathType Leaf) -or [System.IO.Path]::GetExtension($BinaryPath) -ne '.exe') {
    throw "BinaryPath $BinaryPath is not an existing .exe file"
}
Assert-PlainItem 'BinaryPath' $BinaryPath
$probe = [System.IO.File]::Open($BinaryPath, [System.IO.FileMode]::Open, [System.IO.FileAccess]::Read, [System.IO.FileShare]::Read)
try {
    if ($probe.ReadByte() -ne 0x4D -or $probe.ReadByte() -ne 0x5A) {
        throw "BinaryPath $BinaryPath is not a Windows executable"
    }
}
finally {
    $probe.Dispose()
}
$binaryHash = (Get-FileHash -LiteralPath $BinaryPath -Algorithm SHA256).Hash

if (-not (Test-Path -LiteralPath $SettingsFile -PathType Leaf)) {
    throw "SettingsFile $SettingsFile is not an existing file"
}
$utf8 = New-Object System.Text.UTF8Encoding($false, $true)
$settings = ConvertFrom-Json -InputObject ([System.IO.File]::ReadAllText($SettingsFile, $utf8))
if ($null -eq $settings -or $null -eq $settings.PSObject.Properties['ConnID']) {
    throw "SettingsFile $SettingsFile is not a runner configuration object"
}
foreach ($key in @('WindowsJobSID', 'WindowsJobCredentialFile')) {
    if ($null -ne $settings.PSObject.Properties[$key]) {
        throw "settings already name $key; the installer creates the job identity"
    }
}
$null = Get-Setting $settings 'ConnID'
$null = Get-Setting $settings 'ServerURL'
$DataRoot = Get-CheckedPath 'DataRoot' (Get-Setting $settings 'DataRoot')
$mount = Get-Setting $settings 'Mount'
$mountPath = Get-CheckedPath 'Mount.Path' (Get-Setting $mount 'Path')
$null = Get-Setting $mount 'Source'
if ((Get-Setting $mount 'FSType') -cne 'NTFS') {
    throw 'settings Mount.FSType must be NTFS'
}
if (-not (Test-Path -LiteralPath $mountPath -PathType Container)) {
    throw "Mount.Path $mountPath is not an existing directory"
}
Assert-Ntfs 'Mount.Path' $mountPath
if (-not (Test-Under $DataRoot $mountPath)) {
    throw "DataRoot $DataRoot is not below Mount.Path $mountPath"
}

$roots = @(@('InstallRoot', $InstallRoot), @('CredentialRoot', $CredentialRoot), @('DataRoot', $DataRoot))
foreach ($root in $roots) {
    Assert-FreshRoot $root[0] $root[1]
}
for ($i = 0; $i -lt $roots.Count; $i++) {
    for ($j = $i + 1; $j -lt $roots.Count; $j++) {
        $a = $roots[$i][1]
        $b = $roots[$j][1]
        if ($a -eq $b -or (Test-Under $a $b) -or (Test-Under $b $a)) {
            throw "$($roots[$i][0]) and $($roots[$j][0]) must be distinct, unnested roots"
        }
    }
}

if (-not (Test-Path -LiteralPath $TokenFile -PathType Leaf)) {
    throw "TokenFile $TokenFile is not an existing file"
}
Assert-PlainItem 'TokenFile' $TokenFile
$tokenDir = [System.IO.Path]::GetDirectoryName($TokenFile)
Assert-PlainItem 'TokenFile directory' $tokenDir
$null = Assert-AdminOnlyAcl 'TokenFile' $TokenFile
if (-not (Assert-AdminOnlyAcl 'TokenFile directory' $tokenDir).AreAccessRulesProtected) {
    throw "TokenFile directory $tokenDir does not have a protected DACL"
}
$tokenLength = (Get-Item -LiteralPath $TokenFile -Force).Length
if ($tokenLength -lt 1 -or $tokenLength -gt 65536) {
    throw "TokenFile $TokenFile has $tokenLength bytes"
}

Add-Type -TypeDefinition @'
using System;
using System.ComponentModel;
using System.Runtime.InteropServices;

public static class UwVesselInstallNative
{
    [StructLayout(LayoutKind.Sequential)]
    private struct LsaUnicodeString
    {
        public ushort Length;
        public ushort MaximumLength;
        public IntPtr Buffer;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct LsaObjectAttributes
    {
        public int Length;
        public IntPtr RootDirectory;
        public IntPtr ObjectName;
        public uint Attributes;
        public IntPtr SecurityDescriptor;
        public IntPtr SecurityQualityOfService;
    }

    [StructLayout(LayoutKind.Sequential)]
    private struct SecurityAttributes
    {
        public int Length;
        public IntPtr SecurityDescriptor;
        public int InheritHandle;
    }

    private const uint PolicyCreateAccount = 0x00000010;
    private const uint PolicyLookupNames = 0x00000800;

    [DllImport("advapi32.dll")]
    private static extern uint LsaOpenPolicy(IntPtr systemName, ref LsaObjectAttributes attributes, uint access, out IntPtr policy);

    [DllImport("advapi32.dll")]
    private static extern uint LsaAddAccountRights(IntPtr policy, byte[] sid, LsaUnicodeString[] rights, uint count);

    [DllImport("advapi32.dll")]
    private static extern uint LsaClose(IntPtr policy);

    [DllImport("advapi32.dll")]
    private static extern int LsaNtStatusToWinError(uint status);

    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)]
    [return: MarshalAs(UnmanagedType.Bool)]
    private static extern bool CreateDirectoryW(string path, ref SecurityAttributes attributes);

    public static void AddAccountRight(byte[] sid, string right)
    {
        LsaObjectAttributes attributes = new LsaObjectAttributes();
        attributes.Length = Marshal.SizeOf(typeof(LsaObjectAttributes));
        IntPtr policy;
        uint status = LsaOpenPolicy(IntPtr.Zero, ref attributes, PolicyCreateAccount | PolicyLookupNames, out policy);
        if (status != 0)
        {
            throw new Win32Exception(LsaNtStatusToWinError(status), "LsaOpenPolicy");
        }
        IntPtr buffer = Marshal.StringToHGlobalUni(right);
        try
        {
            LsaUnicodeString[] rights = new LsaUnicodeString[1];
            rights[0].Buffer = buffer;
            rights[0].Length = (ushort)(right.Length * 2);
            rights[0].MaximumLength = (ushort)(right.Length * 2 + 2);
            status = LsaAddAccountRights(policy, sid, rights, 1);
            if (status != 0)
            {
                throw new Win32Exception(LsaNtStatusToWinError(status), "LsaAddAccountRights " + right);
            }
        }
        finally
        {
            Marshal.FreeHGlobal(buffer);
            LsaClose(policy);
        }
    }

    public static void CreateFreshDirectory(string path, byte[] securityDescriptor)
    {
        GCHandle pinned = GCHandle.Alloc(securityDescriptor, GCHandleType.Pinned);
        try
        {
            SecurityAttributes attributes = new SecurityAttributes();
            attributes.Length = Marshal.SizeOf(typeof(SecurityAttributes));
            attributes.SecurityDescriptor = pinned.AddrOfPinnedObject();
            if (!CreateDirectoryW(path, ref attributes))
            {
                throw new Win32Exception(Marshal.GetLastWin32Error(), "CreateDirectory " + path);
            }
        }
        finally
        {
            pinned.Free();
        }
    }
}
'@

$expected = '{"User":"probe","SID":"S-1-0-0","Password":[65,0]}'
$serialized = ConvertTo-CredentialJson 'probe' 'S-1-0-0' ([int[]](65, 0))
if ($serialized -cne $expected) {
    throw "this PowerShell serializes the job credential as $serialized, want $expected; nothing was written"
}

# ---- Installation: every object created from here on is owned and kept, also on failure. ----

$jobCredentialDir = [System.IO.Path]::Combine($InstallRoot, 'job-credential')
$jobCredentialFile = [System.IO.Path]::Combine($jobCredentialDir, 'job-credential.json')
$configPath = [System.IO.Path]::Combine($InstallRoot, 'runner-config.json')
$installedBinary = [System.IO.Path]::Combine($InstallRoot, 'uw-vessel.exe')
$binaryPathName = '"' + $installedBinary + '" service -config "' + $configPath + '"'

$serviceChars = $null
$jobChars = $null
$jobUnits = $null
$serviceSecure = $null
$jobSecure = $null
$tokenBytes = $null
$credentialBytes = $null
$credentialJson = $null
try {
    $serviceChars = New-RandomChars 32
    $jobChars = New-RandomChars 32
    $serviceSecure = ConvertTo-SecureChars $serviceChars
    $jobSecure = ConvertTo-SecureChars $jobChars

    $serviceAccount = New-LocalUser -Name $ServiceUser -Password $serviceSecure -Description 'UW Vessel runner service' -PasswordNeverExpires -UserMayNotChangePassword -AccountNeverExpires
    $owned.Add("local user $ServiceUser")
    $jobAccount = New-LocalUser -Name $JobUser -Password $jobSecure -Description 'UW Vessel runner jobs' -PasswordNeverExpires -UserMayNotChangePassword -AccountNeverExpires
    $owned.Add("local user $JobUser")
    $serviceSid = $serviceAccount.SID
    $jobSid = $jobAccount.SID
    if ($serviceSid.Value -eq $jobSid.Value) {
        throw 'the service and job users share a SID'
    }

    foreach ($right in @('SeServiceLogonRight', 'SeAssignPrimaryTokenPrivilege', 'SeIncreaseQuotaPrivilege')) {
        [UwVesselInstallNative]::AddAccountRight((Get-SidBytes $serviceSid), $right)
    }
    [UwVesselInstallNative]::AddAccountRight((Get-SidBytes $jobSid), 'SeBatchLogonRight')

    $serviceRead = @{ Sid = $serviceSid; Rights = 'Read, Synchronize' }
    $serviceFull = @{ Sid = $serviceSid; Rights = 'FullControl' }
    $jobWrite = @{ Sid = $jobSid; Rights = 'Modify, Synchronize' }
    New-FreshDirectory $InstallRoot @(@{ Sid = $serviceSid; Rights = 'ReadAndExecute, Synchronize' })
    New-FreshDirectory $jobCredentialDir @($serviceRead)
    New-FreshDirectory $CredentialRoot @($serviceRead)
    New-FreshDirectory $DataRoot @($serviceFull)
    New-FreshDirectory ([System.IO.Path]::Combine($DataRoot, 'state')) @($serviceFull)
    New-FreshDirectory ([System.IO.Path]::Combine($DataRoot, 'workspace')) @($serviceFull, $jobWrite)
    New-FreshDirectory ([System.IO.Path]::Combine($DataRoot, 'cache')) @($serviceFull, $jobWrite)

    Copy-FreshFile $BinaryPath $installedBinary
    if ((Get-FileHash -LiteralPath $installedBinary -Algorithm SHA256).Hash -ne $binaryHash) {
        throw "$installedBinary is not the exact binary $BinaryPath"
    }

    $tokenBytes = [System.IO.File]::ReadAllBytes($TokenFile)
    New-FreshFile ([System.IO.Path]::Combine($CredentialRoot, 'runner-token')) $tokenBytes

    $jobUnits = [int[]]::new($jobChars.Length + 1)
    for ($i = 0; $i -lt $jobChars.Length; $i++) {
        $jobUnits[$i] = [int]$jobChars[$i]
    }
    $credentialJson = ConvertTo-CredentialJson $JobUser $jobSid.Value $jobUnits
    $back = ConvertFrom-Json -InputObject $credentialJson
    if ($back.User -cne $JobUser -or $back.SID -cne $jobSid.Value -or @($back.Password).Count -ne $jobUnits.Length -or
        @($back.Password)[-1] -ne 0 -or @(@($back.Password) | Where-Object { $_ -eq 0 }).Count -ne 1) {
        throw 'the job credential does not round-trip as User, SID and a NUL-terminated UTF-16 Password'
    }
    $back = $null
    $credentialBytes = (New-Object System.Text.UTF8Encoding($false)).GetBytes($credentialJson)
    New-FreshFile $jobCredentialFile $credentialBytes

    $settings | Add-Member -NotePropertyName 'WindowsJobSID' -NotePropertyValue $jobSid.Value
    $settings | Add-Member -NotePropertyName 'WindowsJobCredentialFile' -NotePropertyValue $jobCredentialFile
    $configJson = ConvertTo-Json -InputObject $settings -Depth 10
    $check = ConvertFrom-Json -InputObject $configJson
    if ($check.WindowsJobSID -cne $jobSid.Value -or $check.WindowsJobCredentialFile -cne $jobCredentialFile -or
        $check.DataRoot -cne $DataRoot -or $check.ConnID -cne $settings.ConnID) {
        throw 'the runner configuration does not round-trip'
    }
    New-FreshFile $configPath ((New-Object System.Text.UTF8Encoding($false)).GetBytes($configJson))

    $serviceCredential = New-Object System.Management.Automation.PSCredential(".\$ServiceUser", $serviceSecure)
    $null = New-Service -Name $ServiceName -BinaryPathName $binaryPathName -DisplayName "UW Vessel runner ($ServiceName)" -Description 'UW Vessel runner (uw-vessel service)' -StartupType Automatic -Credential $serviceCredential
    $serviceCredential = $null
    $owned.Add("service $ServiceName")
    $null = New-ItemProperty -LiteralPath "HKLM:\SYSTEM\CurrentControlSet\Services\$ServiceName" -Name 'Environment' -PropertyType MultiString -Value @("CREDENTIALS_DIRECTORY=$CredentialRoot")

    $registered = Get-CimInstance -ClassName Win32_Service -Filter "Name='$ServiceName'"
    if ($null -eq $registered -or $registered.PathName -ne $binaryPathName -or
        -not ([string]$registered.StartName).EndsWith('\' + $ServiceUser, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "service $ServiceName is not registered as $binaryPathName under .\$ServiceUser"
    }
}
catch {
    [Console]::Error.WriteLine('uw-vessel install failed; nothing is rolled back. Kept owned objects: ' + ($owned -join '; '))
    throw
}
finally {
    foreach ($array in @($serviceChars, $jobChars, $jobUnits, $tokenBytes, $credentialBytes)) {
        if ($null -ne $array) {
            [Array]::Clear($array, 0, $array.Length)
        }
    }
    foreach ($secure in @($serviceSecure, $jobSecure)) {
        if ($null -ne $secure) {
            $secure.Dispose()
        }
    }
    $credentialJson = $null
}

Write-Output "service $ServiceName runs $binaryPathName as .\$ServiceUser ($($serviceSid.Value)); registered, not started"
Write-Output "job user $JobUser ($($jobSid.Value)); job credential file $jobCredentialFile"
Write-Output "credentials directory $CredentialRoot; data root $DataRoot with state, workspace and cache"
