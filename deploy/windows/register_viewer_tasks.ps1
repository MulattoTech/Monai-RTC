[CmdletBinding(SupportsShouldProcess)]
param()

$ErrorActionPreference = 'Stop'
$root = Join-Path $env:LOCALAPPDATA 'Monai-RTC'
$python = Join-Path $root 'viewer-env/Scripts/python.exe'
$pythonw = Join-Path $root 'viewer-env/Scripts/pythonw.exe'
$entry = (Resolve-Path -LiteralPath (Join-Path $PSScriptRoot 'start_viewer_task.py')).Path
$user = [Security.Principal.WindowsIdentity]::GetCurrent()
$modes = [ordered]@{Local='local'; Remote='remote'; LAN='lan'}
$actions = @{}
if (-not (Test-Path -LiteralPath $pythonw -PathType Leaf)) { throw 'Viewer Python environment is missing.' }

foreach ($name in $modes.Keys) {
    $mode = $modes[$name]
    # Use the existing LAN listener's console interpreter. Windows firewall
    # policy can distinguish its executable from the windowless interpreter.
    $execute = if ($mode -eq 'lan') { $python } else { $pythonw }
    & $python $entry $mode $root --check
    if ($LASTEXITCODE -ne 0) { throw "Startup configuration is invalid for $mode." }
    $taskName = "MonaiRTC Viewer $name"
    $taskArgs = '"{0}" {1} "{2}"' -f $entry, $mode, $root
    $existing = Get-ScheduledTask -TaskName $taskName -TaskPath '\' -ErrorAction SilentlyContinue
    if ($existing -and ($existing.Actions.Count -ne 1 -or
        $existing.Actions.Execute -notin ($python, $pythonw) -or $existing.Actions.Arguments -ne $taskArgs -or
        $existing.Principal.UserId -notin ($user.Name, $user.User.Value, $env:USERNAME))) {
        throw "Existing task $taskName is owned by a different installation."
    }
    $actions[$name] = New-ScheduledTaskAction -Execute $execute -Argument $taskArgs -WorkingDirectory $root
}

$trigger = New-ScheduledTaskTrigger -AtLogOn -User $user.Name
$principal = New-ScheduledTaskPrincipal -UserId $user.Name -LogonType Interactive -RunLevel Limited
$options = @{
    MultipleInstances='IgnoreNew'; StartWhenAvailable=$true; RestartCount=10
    RestartInterval=(New-TimeSpan -Minutes 1); ExecutionTimeLimit=[TimeSpan]::Zero
    AllowStartIfOnBatteries=$true; DontStopIfGoingOnBatteries=$true
}
$settings = New-ScheduledTaskSettingsSet @options

foreach ($name in $modes.Keys) {
    $taskName = "MonaiRTC Viewer $name"
    if ($PSCmdlet.ShouldProcess($taskName, 'Register current-user sign-in task')) {
        $registration = @{TaskName=$taskName; TaskPath='\'; Action=$actions[$name]; Principal=$principal; Trigger=$trigger; Settings=$settings}
        Register-ScheduledTask @registration -Force | Out-Null
    }
}
