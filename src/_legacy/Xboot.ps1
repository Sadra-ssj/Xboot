# .Xboot - Windows bootable USB maker (UEFI + Legacy BIOS, MBR + FAT32)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing

trap {
    [void][System.Windows.Forms.MessageBox]::Show(($_ | Out-String), '.Xboot')
    exit 1
}

if (-not ('XbNative' -as [type])) {
    Add-Type -TypeDefinition @'
using System;
using System.Runtime.InteropServices;
public static class XbNative {
    [DllImport("ntdll.dll")] public static extern int NtSuspendProcess(IntPtr handle);
    [DllImport("ntdll.dll")] public static extern int NtResumeProcess(IntPtr handle);
    [DllImport("user32.dll")] public static extern bool SetProcessDPIAware();
}
'@
}
try { [void][XbNative]::SetProcessDPIAware() } catch { }
[System.Windows.Forms.Application]::EnableVisualStyles()
try { [System.Windows.Forms.Application]::SetCompatibleTextRenderingDefault($false) } catch { }

# ------------------------------------------------------------------
# State and theme
# ------------------------------------------------------------------
$global:G = @{
    Paused = $false; Abort = $null; Running = $false; Suspended = $false; InProc = $false
    ForceClose = $false; Iso = ''; Disk = -1; Rc = 0; RoboOk = $false
    T0 = (Get-Date); HwStopped = $false; H0 = 0; Mg = 24; PauseStatus = ''; Shown = $false; Buf = @()
    LogFile = (Join-Path $env:TEMP 'Xboot.log')
}
$global:UI = @{}
$global:C = @{
    Bg         = [System.Drawing.Color]::FromArgb(250, 250, 252)
    Text       = [System.Drawing.Color]::FromArgb(24, 24, 32)
    Gray       = [System.Drawing.Color]::FromArgb(120, 124, 136)
    Line       = [System.Drawing.Color]::FromArgb(212, 214, 224)
    Track      = [System.Drawing.Color]::FromArgb(230, 232, 240)
    Accent     = [System.Drawing.Color]::FromArgb(108, 71, 255)
    AccentDark = [System.Drawing.Color]::FromArgb(86, 50, 226)
    Red        = [System.Drawing.Color]::FromArgb(214, 40, 40)
    Green      = [System.Drawing.Color]::FromArgb(22, 150, 80)
    Amber      = [System.Drawing.Color]::FromArgb(217, 140, 0)
    White      = [System.Drawing.Color]::White
    Purple     = [System.Drawing.Color]::FromArgb(128, 0, 160)
}

function New-Fnt([string]$name, [double]$size, [string]$style) {
    if (-not $style) { $style = 'Regular' }
    return (New-Object System.Drawing.Font($name, [single]$size, [System.Drawing.FontStyle]$style))
}

function New-Lbl([string]$text, [int]$x, [int]$y, [int]$w, [int]$h, $font, $color) {
    $l = New-Object System.Windows.Forms.Label
    $l.AutoSize = $false
    $l.Text = $text
    $l.Location = New-Object System.Drawing.Point($x, $y)
    $l.Size = New-Object System.Drawing.Size($w, $h)
    $l.Font = $font
    $l.ForeColor = $color
    $l.BackColor = [System.Drawing.Color]::Transparent
    return $l
}

function New-Btn([string]$text, [int]$x, [int]$y, [int]$w, [int]$h, [bool]$primary) {
    $b = New-Object System.Windows.Forms.Button
    $b.Text = $text
    $b.Location = New-Object System.Drawing.Point($x, $y)
    $b.Size = New-Object System.Drawing.Size($w, $h)
    $b.FlatStyle = 'Flat'
    $b.UseVisualStyleBackColor = $false
    $b.Cursor = [System.Windows.Forms.Cursors]::Hand
    $b.Font = New-Fnt 'Segoe UI' 9.5 'Regular'
    if ($primary) {
        $b.BackColor = $C.Accent
        $b.ForeColor = $C.White
        $b.FlatAppearance.BorderSize = 0
        $b.FlatAppearance.MouseOverBackColor = $C.AccentDark
    } else {
        $b.BackColor = $C.White
        $b.ForeColor = $C.Text
        $b.FlatAppearance.BorderSize = 1
        $b.FlatAppearance.BorderColor = $C.Line
        $b.FlatAppearance.MouseOverBackColor = [System.Drawing.Color]::FromArgb(242, 242, 248)
    }
    return $b
}

function Set-PrimaryEnabled([bool]$on) {
    $UI.BtnStart.Enabled = $on
    if ($on) { $UI.BtnStart.BackColor = $C.Accent } else { $UI.BtnStart.BackColor = $C.Track }
}

# ------------------------------------------------------------------
# UI helpers
# ------------------------------------------------------------------
function Add-Log([string]$msg, [string]$kind = 'info') {
    $color = $C.Text
    if ($kind -eq 'error') { $color = $C.Red }
    elseif ($kind -eq 'ok') { $color = $C.Green }
    elseif ($kind -eq 'warn') { $color = $C.Amber }
    $line = (Get-Date).ToString('HH:mm:ss') + '   ' + $msg
    try { Add-Content -LiteralPath $G.LogFile -Value $line -ErrorAction SilentlyContinue } catch { }
    $rt = $UI.Log
    if ($rt -and (-not $rt.IsDisposed)) {
        if ($G.Shown) {
            $rt.SelectionStart = $rt.TextLength
            $rt.SelectionLength = 0
            $rt.SelectionColor = $color
            $rt.AppendText($line + "`r`n")
            $rt.ScrollToCaret()
        } else {
            $G.Buf += $line
        }
    }
    if ($G.Shown) { [System.Windows.Forms.Application]::DoEvents() }
}

function Set-BarColor([string]$mode) {
    $col = $C.Accent
    if ($mode -eq 'error') { $col = $C.Red }
    elseif ($mode -eq 'paused') { $col = $C.Amber }
    elseif ($mode -eq 'done') { $col = $C.Green }
    $UI.Fill.BackColor = $col
}

function Set-Progress([int]$p, [string]$text) {
    if ($p -lt 0) { $p = 0 }
    if ($p -gt 100) { $p = 100 }
    $G.Pct = $p
    $UI.Fill.Width = [int]($UI.Track.Width * $p / 100)
    $UI.Pct.Text = "$p%"
    if ($text) { $UI.Status.Text = $text }
    [System.Windows.Forms.Application]::DoEvents()
}

function Set-Stats([string]$text) {
    $UI.Stats.Text = $text
}

function Fmt-Time([double]$sec) {
    if ($sec -lt 0) { $sec = 0 }
    $m = [int][math]::Floor($sec / 60)
    $s = [int][math]::Floor($sec % 60)
    return ('{0}:{1:00}' -f $m, $s)
}

function Show-Details([bool]$on) {
    $UI.Log.Visible = $on
    if ($on) {
        $UI.BtnDetails.Text = 'Hide details'
        $h = $UI.Log.Bottom + $G.Mg
    } else {
        $UI.BtnDetails.Text = 'Details'
        $h = $G.H0
    }
    if ($h -gt 0) {
        $UI.Form.ClientSize = New-Object System.Drawing.Size($UI.Form.ClientSize.Width, $h)
    }
}

function Set-State([string]$state) {
    $run = ($state -eq 'running')
    $done = ($state -eq 'done')
    $UI.IsoBox.Enabled = (-not $run) -and (-not $done)
    $UI.BtnBrowse.Enabled = (-not $run) -and (-not $done)
    $UI.Combo.Enabled = (-not $run) -and (-not $done)
    $UI.BtnRefresh.Enabled = (-not $run) -and (-not $done)
    $UI.Chk.Enabled = (-not $run) -and (-not $done)
    $UI.BtnPause.Enabled = $run
    $UI.BtnRestart.Enabled = ($run -or ($state -eq 'error'))
    $UI.BtnStart.Visible = (-not $done)
    $UI.LblReady.Visible = $done
    $UI.BtnOk.Visible = $done
    if ($state -eq 'idle') { $UI.BtnStart.Text = 'Start'; Set-PrimaryEnabled $true }
    elseif ($run) { $UI.BtnStart.Text = 'Working...'; Set-PrimaryEnabled $false }
    elseif ($state -eq 'error') { $UI.BtnStart.Text = 'Start again'; Set-PrimaryEnabled $true }
    if ($run) { $UI.BtnPause.Text = 'Pause' }
}

function Get-UsbList {
    $UI.Combo.Items.Clear()
    try {
        $disks = @(Get-Disk | Where-Object { $_.BusType -eq 'USB' -and (-not $_.IsSystem) -and (-not $_.IsBoot) })
        foreach ($d in $disks) {
            $gb = [math]::Round($d.Size / 1GB, 1)
            [void]$UI.Combo.Items.Add(("Disk {0}   |   {1}   |   {2} GB" -f $d.Number, ([string]$d.FriendlyName).Trim(), $gb))
        }
        if ($UI.Combo.Items.Count -gt 0) {
            $UI.Combo.SelectedIndex = 0
        } else {
            $UI.Status.Text = 'No USB drive found. Plug one in and press Refresh.'
        }
    } catch {
        Add-Log ('Could not list disks: ' + $_.Exception.Message) 'error'
    }
}

function Validate-Input {
    $iso = $UI.IsoBox.Text.Trim().Trim('"')
    if ((-not $iso) -or (-not (Test-Path -LiteralPath $iso -PathType Leaf))) {
        [void][System.Windows.Forms.MessageBox]::Show('Please choose a valid ISO file.', '.Xboot', 'OK', 'Warning')
        return $false
    }
    if ($UI.Combo.SelectedIndex -lt 0) {
        [void][System.Windows.Forms.MessageBox]::Show('Please select a USB drive.', '.Xboot', 'OK', 'Warning')
        return $false
    }
    if (-not $UI.Chk.Checked) {
        [void][System.Windows.Forms.MessageBox]::Show('Please tick the box to confirm that everything on the USB drive can be erased.', '.Xboot', 'OK', 'Warning')
        return $false
    }
    $m = [regex]::Match([string]$UI.Combo.SelectedItem, '^Disk (\d+)')
    if (-not $m.Success) {
        [void][System.Windows.Forms.MessageBox]::Show('Could not read the selected disk number.', '.Xboot', 'OK', 'Error')
        return $false
    }
    $q = 'ALL DATA on ' + ([string]$UI.Combo.SelectedItem -replace '\s+', ' ') + ' will be permanently erased.' + "`r`n`r`n" + 'Continue?'
    $r = [System.Windows.Forms.MessageBox]::Show($q, '.Xboot', 'YesNo', 'Warning')
    if ($r -ne 'Yes') { return $false }
    $G.Iso = $iso
    $G.Disk = [int]$m.Groups[1].Value
    return $true
}

# ------------------------------------------------------------------
# Abort / pause / process helpers
# ------------------------------------------------------------------
function Check-Abort {
    [System.Windows.Forms.Application]::DoEvents()
    while ($G.Paused -and (-not $G.Abort)) {
        Start-Sleep -Milliseconds 120
        [System.Windows.Forms.Application]::DoEvents()
    }
    if ($G.Abort) { throw 'ABORT' }
}

# Runs an external program hidden. Keeps the UI alive, supports Pause (suspends the
# process), Resume and Abort (kills the process tree). Exit code goes to $G.Rc.
function Invoke-Proc([string]$file, [string]$procArgs, [scriptblock]$tick, [bool]$pausable) {
    Check-Abort
    $psi = New-Object System.Diagnostics.ProcessStartInfo
    $psi.FileName = $file
    $psi.Arguments = $procArgs
    $psi.UseShellExecute = $false
    $psi.CreateNoWindow = $true
    $p = [System.Diagnostics.Process]::Start($psi)
    $G.InProc = $true
    $UI.BtnPause.Enabled = $pausable
    try {
        while (-not $p.HasExited) {
            [System.Windows.Forms.Application]::DoEvents()
            if ($G.Abort) {
                try { & "$env:SystemRoot\System32\taskkill.exe" /PID $p.Id /T /F 2>&1 | Out-Null } catch { }
                $G.Suspended = $false
                throw 'ABORT'
            }
            if ($pausable -and $G.Paused -and (-not $G.Suspended)) {
                [void][XbNative]::NtSuspendProcess($p.Handle)
                $G.Suspended = $true
            }
            if ((-not $G.Paused) -and $G.Suspended) {
                [void][XbNative]::NtResumeProcess($p.Handle)
                $G.Suspended = $false
            }
            if ($tick -and (-not $G.Paused)) { & $tick | Out-Null }
            Start-Sleep -Milliseconds 150
        }
        $p.WaitForExit()
        $G.Rc = $p.ExitCode
    } finally {
        if ($p -and (-not $p.HasExited)) {
            try { & "$env:SystemRoot\System32\taskkill.exe" /PID $p.Id /T /F 2>&1 | Out-Null } catch { }
        }
        $G.Suspended = $false
        $G.InProc = $false
        if ($G.Running -and (-not $UI.Form.IsDisposed)) { $UI.BtnPause.Enabled = $true }
    }
}

function Get-RoboErrors([string]$log) {
    $out = @()
    try {
        if (Test-Path -LiteralPath $log) {
            $out = @(Select-String -LiteralPath $log -Pattern 'ERROR' -ErrorAction SilentlyContinue | Select-Object -Last 3 | ForEach-Object { $_.Line.Trim() })
        }
    } catch { }
    return ($out -join ' | ')
}

# Runs robocopy, retries once on failure. Result goes to $G.RoboOk.
function Invoke-Robo([string]$label, [string]$roboArgs, [scriptblock]$tick, [string]$log) {
    $G.RoboOk = $false
    for ($attempt = 1; $attempt -le 2; $attempt++) {
        Invoke-Proc "$env:SystemRoot\System32\robocopy.exe" $roboArgs $tick $true
        if ($G.Rc -lt 8) { $G.RoboOk = $true; return }
        Add-Log ($label + ' failed (code ' + $G.Rc + '). ' + (Get-RoboErrors $log)) 'warn'
        if ($attempt -lt 2) {
            Add-Log 'Retrying...' 'warn'
            Start-Sleep -Seconds 2
            Check-Abort
        }
    }
}

function Cleanup-Job {
    try { if ($G.Iso) { Dismount-DiskImage -ImagePath $G.Iso -ErrorAction SilentlyContinue | Out-Null } } catch { }
    try {
        if ($G.HwStopped) {
            Start-Service -Name ShellHWDetection -ErrorAction SilentlyContinue
            $G.HwStopped = $false
        }
    } catch { }
    try {
        $dp = Join-Path $env:TEMP 'xboot_dp.txt'
        if (Test-Path -LiteralPath $dp) { Remove-Item -LiteralPath $dp -Force -ErrorAction SilentlyContinue }
    } catch { }
}

# ------------------------------------------------------------------
# The actual work
# ------------------------------------------------------------------
function Do-Work {
    $iso = $G.Iso
    $disk = [int]$G.Disk
    $robLog = Join-Path $env:TEMP 'xboot_robocopy.log'
    $dismLog = Join-Path $env:TEMP 'xboot_dism.log'
    foreach ($lf in @($robLog, $dismLog)) {
        if (Test-Path -LiteralPath $lf) { Remove-Item -LiteralPath $lf -Force -ErrorAction SilentlyContinue }
    }

    # ---- 1. Checks (0-3%)
    Set-Progress 1 'Checking the ISO and the USB drive...'
    Add-Log 'Checking the ISO and the USB drive...'
    if (-not (Test-Path -LiteralPath $iso -PathType Leaf)) { throw 'ISO file not found.' }
    $d = Get-Disk -Number $disk
    if ($d.BusType -ne 'USB') { throw 'The selected disk is not a USB drive.' }
    if ($d.IsSystem -or $d.IsBoot) { throw 'The selected disk is a system disk. Aborting for safety.' }
    Check-Abort

    # The ISO must not live on the drive we are about to erase
    $isoRoot = [System.IO.Path]::GetPathRoot($iso)
    if ($isoRoot -match '^([A-Za-z]):') {
        $isoPart = Get-Partition -DriveLetter $Matches[1] -ErrorAction SilentlyContinue
        if ($isoPart -and ($isoPart.DiskNumber -eq $disk)) { throw 'The ISO file is stored on the selected USB drive. Copy it to another disk first.' }
    }

    # ---- 2. Mount and check the ISO BEFORE anything is erased (1-3%)
    Set-Progress 2 'Mounting the ISO...'
    Add-Log 'Mounting the ISO...'
    Mount-DiskImage -ImagePath $iso | Out-Null
    $isoL = $null
    for ($i = 0; ($i -lt 20) -and (-not $isoL); $i++) {
        $v = Get-DiskImage -ImagePath $iso | Get-Volume -ErrorAction SilentlyContinue | Select-Object -First 1
        if ($v -and $v.DriveLetter) { $isoL = [string]$v.DriveLetter } else { Start-Sleep -Milliseconds 500; Check-Abort }
    }
    if (-not $isoL) { throw 'Could not mount the ISO file.' }
    $src = $isoL + ':\'
    if (-not (Test-Path -LiteralPath ($src + 'sources'))) { throw 'This does not look like a Windows installation ISO (no "sources" folder).' }
    Add-Log ('ISO mounted as ' + $isoL + ':') 'ok'
    Check-Abort

    # ---- 3. Scan the ISO
    Set-Progress 3 'Scanning the ISO...'
    $files = @(Get-ChildItem -LiteralPath $src -Recurse -File -Force -ErrorAction SilentlyContinue)
    if ($files.Count -eq 0) { throw 'The ISO appears to be empty.' }
    $total = [double](($files | Measure-Object -Property Length -Sum).Sum)

    $limit = 4294967295
    $split = $false
    $wimFile = $null
    foreach ($fi in $files) {
        if ($fi.Length -gt $limit) {
            if ($fi.FullName -ieq ($src + 'sources\install.wim')) {
                $split = $true
                $wimFile = $fi
            } else {
                throw ('This ISO contains a file larger than 4 GB that FAT32 cannot hold: ' + $fi.FullName.Substring(3) + '. Use an ISO whose setup image is install.wim.')
            }
        }
    }
    if ([math]::Min([double]$d.Size, [double]32000MB) -lt ($total + 256MB)) { throw 'The USB drive is too small for this ISO.' }
    Check-Abort

    # Stop the Windows "format this disk?" popups while we work
    try {
        $svc = Get-Service -Name ShellHWDetection -ErrorAction Stop
        if ($svc.Status -eq 'Running') {
            Stop-Service -Name ShellHWDetection -Force -ErrorAction Stop
            $G.HwStopped = $true
        }
    } catch { }

    # ---- 4. Partition and format (4-12%)
    Set-Progress 4 'Preparing the USB drive...'
    Add-Log ('Erasing Disk ' + $disk + ' and creating an MBR + FAT32 active partition...')
    $sizeClause = ''
    if ($d.Size -gt 32000MB) { $sizeClause = 'size=32000' }
    $usb = $null
    $dp = Join-Path $env:TEMP 'xboot_dp.txt'
    $units = @('unit=32768', '')
    foreach ($unit in $units) {
        $lines = @(
            "select disk $disk",
            'clean',
            'convert mbr',
            "create partition primary $sizeClause",
            "format fs=fat32 quick $unit label=XBOOT",
            'active',
            'assign',
            'exit'
        )
        Set-Content -LiteralPath $dp -Value $lines -Encoding ASCII
        $t0 = Get-Date
        $tickFmt = {
            $sec = ((Get-Date) - $t0).TotalSeconds
            Set-Progress ([int](4 + [math]::Min(7, $sec / 2))) ''
        }
        Invoke-Proc "$env:SystemRoot\System32\diskpart.exe" "/s `"$dp`"" $tickFmt $false
        $dpRc = $G.Rc
        Remove-Item -LiteralPath $dp -Force -ErrorAction SilentlyContinue

        $usb = $null
        for ($i = 0; ($i -lt 20) -and (-not $usb); $i++) {
            Start-Sleep -Milliseconds 700
            Check-Abort
            $part = Get-Partition -DiskNumber $disk -ErrorAction SilentlyContinue |
                Where-Object { $_.DriveLetter -match '[A-Z]' } | Select-Object -First 1
            if ($part) { $usb = [string]$part.DriveLetter }
        }
        if ($usb) {
            $vol = Get-Volume -DriveLetter $usb -ErrorAction SilentlyContinue
            if ($vol -and ($vol.FileSystem -eq 'FAT32')) { break }
        }
        $usb = $null
        Add-Log ('Formatting attempt did not succeed (diskpart code ' + $dpRc + '). Trying another way...') 'warn'
    }
    if (-not $usb) { throw 'Could not create a FAT32 partition on the USB drive. Unplug it, plug it in again (try another USB port) and press Start again.' }
    $dst = $usb + ':\'
    Add-Log ('USB drive is ready as ' + $usb + ': (FAT32)') 'ok'
    Set-Progress 12 'USB drive is ready'

    $di = New-Object System.IO.DriveInfo($usb)
    if ($di.AvailableFreeSpace -lt ($total + 256MB)) { throw 'The USB drive is too small for this ISO.' }

    $S = @{ Base = [double]($di.TotalSize - $di.AvailableFreeSpace); Total = $total; LastT = (Get-Date); LastB = 0.0; Speed = 0.0; Slow = $false; T0 = (Get-Date) }
    $tick = {
        $now = Get-Date
        if (($now - $S.LastT).TotalMilliseconds -ge 700) {
            $used = [double]($di.TotalSize - $di.AvailableFreeSpace) - $S.Base
            if ($used -lt 0) { $used = 0.0 }
            $dt = ($now - $S.LastT).TotalSeconds
            if ($dt -gt 5) {
                $S.LastT = $now
                $S.LastB = $used
                $S.T0 = $S.T0.AddSeconds($dt)
                return
            }
            $inst = ($used - $S.LastB) / $dt
            if ($inst -lt 0) { $inst = 0.0 }
            if ($S.Speed -le 0) { $S.Speed = $inst } else { $S.Speed = 0.8 * $S.Speed + 0.2 * $inst }
            $S.LastT = $now
            $S.LastB = $used
            $frac = [math]::Min(1.0, $used / $S.Total)
            Set-Progress ([int](18 + 75 * $frac)) ''
            $txt = ('{0:N1} MB/s' -f ($S.Speed / 1MB))
            if ($S.Speed -gt 100000) {
                $txt += '   |   ' + (Fmt-Time (($S.Total - $used) / $S.Speed)) + ' left'
            }
            Set-Stats $txt
            if ((-not $S.Slow) -and ($used -gt 200MB) -and (($now - $S.T0).TotalSeconds -gt 40) -and (($S.Speed / 1MB) -lt 12)) {
                $S.Slow = $true
                Add-Log 'The drive is writing slowly. A blue USB 3.0 port and a USB 3.0 drive are much faster than a USB 2.0 port.' 'warn'
            }
        }
    }

    # ---- 5. Copy (18-93%)
    Set-Progress 18 'Copying Windows files...'
    Add-Log 'Copying Windows files...'
    $xf = ''
    if ($split) {
        $xf = ' /XF install.wim'
        Add-Log 'install.wim is larger than 4 GB. It will be split automatically after copying.' 'warn'
    }
    $common = '/E /R:2 /W:2 /NFL /NDL /NJH /NJS /NP'
    $argsA = "$src $dst $common /MT:8 /MAX:104857599$xf /LOG+:`"$robLog`""
    Invoke-Robo 'File copy' $argsA $tick $robLog
    if (-not $G.RoboOk) { throw ('Copying files failed. ' + (Get-RoboErrors $robLog) + '  Log: ' + $robLog) }

    $argsB = "$src $dst $common /MIN:104857600$xf /LOG+:`"$robLog`""
    Invoke-Robo 'Large file copy' ($argsB + ' /J') $tick $robLog
    if (-not $G.RoboOk) {
        Add-Log 'Trying the large files again in normal mode...' 'warn'
        Invoke-Robo 'Large file copy' $argsB $tick $robLog
    }
    if (-not $G.RoboOk) { throw ('Copying large files failed. ' + (Get-RoboErrors $robLog) + '  Log: ' + $robLog) }
    Add-Log 'Files copied.' 'ok'
    Check-Abort

    if ($split) {
        $UI.Status.Text = 'Splitting install.wim (the longest step)...'
        Add-Log 'Splitting install.wim into 3800 MB parts...'
        $dargs = "/Split-Image /ImageFile:`"$($src)sources\install.wim`" /SWMFile:`"$($dst)sources\install.swm`" /FileSize:3800 /LogPath:`"$dismLog`""
        Invoke-Proc "$env:SystemRoot\System32\dism.exe" $dargs $tick $true
        if ($G.Rc -ne 0) { throw ('Splitting install.wim failed (DISM code ' + $G.Rc + '). Log: ' + $dismLog) }
        Add-Log 'install.wim split successfully.' 'ok'
    }
    Check-Abort

    # ---- 6. Flush and verify (93-97%)
    Set-Progress 93 'Finishing (writing data to the drive)...'
    try { Write-VolumeCache -DriveLetter $usb -ErrorAction SilentlyContinue } catch { }
    Set-Progress 95 'Verifying files...'
    Add-Log 'Verifying files...'
    $dstFiles = @{}
    Get-ChildItem -LiteralPath $dst -Recurse -File -Force -ErrorAction SilentlyContinue | ForEach-Object {
        $dstFiles[$_.FullName.Substring(3).ToLowerInvariant()] = $_.Length
    }
    $bad = New-Object System.Collections.ArrayList
    $n = 0
    foreach ($fi in $files) {
        $n++
        if (($n % 200) -eq 0) { Check-Abort }
        $rel = $fi.FullName.Substring(3).ToLowerInvariant()
        if ($split -and ($rel -eq 'sources\install.wim')) { continue }
        if ((-not $dstFiles.ContainsKey($rel)) -or ($dstFiles[$rel] -ne $fi.Length)) { [void]$bad.Add($rel) }
    }
    if ($bad.Count -gt 0) {
        $first = @($bad | Select-Object -First 3) -join ', '
        throw ('Verification failed. ' + $bad.Count + ' file(s) are missing or incomplete on the USB drive, for example: ' + $first)
    }
    if ($split) {
        $swmSum = 0.0
        foreach ($k in @($dstFiles.Keys)) {
            if ($k -like 'sources\install*.swm') { $swmSum += [double]$dstFiles[$k] }
        }
        if ($swmSum -lt ($wimFile.Length * 0.99)) { throw 'Verification failed: the split install image on the USB drive is incomplete.' }
    }
    $hasUefi = $dstFiles.ContainsKey('efi\boot\bootx64.efi')
    $hasBios = $dstFiles.ContainsKey('bootmgr')
    if ((-not $hasUefi) -and (-not $hasBios)) { throw 'This ISO has no boot files (bootmgr / efi\boot\bootx64.efi). It is not a bootable Windows ISO.' }
    if (-not $hasUefi) { Add-Log 'Note: this ISO has no UEFI boot file. The drive will boot in Legacy BIOS mode only.' 'warn' }
    Add-Log 'All files verified.' 'ok'
    Check-Abort

    # ---- 7. Boot code for Legacy BIOS (97-99%)
    Set-Progress 97 'Writing boot code...'
    $bs = $src + 'boot\bootsect.exe'
    if (Test-Path -LiteralPath $bs) {
        Invoke-Proc $bs "/nt60 $($usb): /force /mbr" $null $false
        if ($G.Rc -ne 0) { Add-Log ('Warning: bootsect returned code ' + $G.Rc + '. Legacy BIOS boot may not work.') 'warn' }
        else { Add-Log 'Boot code written.' 'ok' }
    } else {
        Add-Log 'bootsect.exe was not found on the ISO. Skipped (UEFI boot is not affected).' 'warn'
    }
}

function Run-Job {
    $G.Running = $true
    $again = $true
    while ($again) {
        $again = $false
        $G.Abort = $null
        $G.Paused = $false
        $G.T0 = Get-Date
        Set-State 'running'
        Set-BarColor 'normal'
        $UI.Status.ForeColor = $C.Text
        Set-Progress 0 'Starting...'
        Set-Stats ''
        try {
            Do-Work
            Cleanup-Job
            $G.Running = $false
            Set-State 'done'
            Set-BarColor 'done'
            Set-Progress 100 'Done'
            $UI.Status.ForeColor = $C.Green
            $elapsed = Fmt-Time (((Get-Date) - $G.T0).TotalSeconds)
            Set-Stats ('Finished in ' + $elapsed)
            Add-Log ('Finished successfully in ' + $elapsed + '.') 'ok'
            $UI.BtnOk.Focus() | Out-Null
        } catch {
            $msg = $_.Exception.Message
            Cleanup-Job
            if ($msg -eq 'ABORT') {
                if ($G.Abort -eq 'restart') {
                    $again = $true
                    Add-Log 'Restarting from the beginning...' 'warn'
                } else {
                    $G.Running = $false
                    $G.ForceClose = $true
                    $UI.Form.Close()
                }
            } else {
                $G.Running = $false
                Add-Log ('ERROR: ' + $msg) 'error'
                Set-State 'error'
                Set-BarColor 'error'
                $UI.Status.ForeColor = $C.Red
                $UI.Status.Text = 'Error: ' + $msg
                Set-Stats ''
                Show-Details $true
            }
        }
    }
}

# ------------------------------------------------------------------
# Window
# ------------------------------------------------------------------
$f = New-Object System.Windows.Forms.Form
$f.AutoScaleDimensions = New-Object System.Drawing.SizeF(96, 96)
$f.AutoScaleMode = 'Dpi'
$f.Text = '.Xboot'
$f.ClientSize = New-Object System.Drawing.Size(560, 440)
$f.StartPosition = 'CenterScreen'
$f.FormBorderStyle = 'FixedSingle'
$f.MaximizeBox = $false
$f.BackColor = $C.Bg
$f.Font = New-Fnt 'Segoe UI' 9 'Regular'
$UI.Form = $f

$capFont = New-Fnt 'Segoe UI Semibold' 8 'Regular'

$lblTitle = New-Lbl '.Xboot' 32 16 300 44 (New-Fnt 'Segoe UI Light' 26 'Regular') $C.Text
$lblSub = New-Lbl 'Windows bootable USB  |  UEFI + Legacy BIOS' 34 62 440 20 (New-Fnt 'Segoe UI' 9 'Regular') $C.Gray

$lblIso = New-Lbl 'ISO IMAGE' 34 104 300 16 $capFont $C.Gray
$UI.IsoBox = New-Object System.Windows.Forms.TextBox
$UI.IsoBox.Location = New-Object System.Drawing.Point(32, 124)
$UI.IsoBox.Size = New-Object System.Drawing.Size(396, 28)
$UI.IsoBox.BorderStyle = 'FixedSingle'
$UI.IsoBox.Font = New-Fnt 'Segoe UI' 10 'Regular'
$UI.BtnBrowse = New-Btn 'Browse' 440 122 88 31 $false

$lblUsb = New-Lbl 'USB DRIVE' 34 166 300 16 $capFont $C.Gray
$UI.Combo = New-Object System.Windows.Forms.ComboBox
$UI.Combo.Location = New-Object System.Drawing.Point(32, 186)
$UI.Combo.Size = New-Object System.Drawing.Size(396, 28)
$UI.Combo.DropDownStyle = 'DropDownList'
$UI.Combo.FlatStyle = 'Flat'
$UI.Combo.BackColor = $C.White
$UI.Combo.Font = New-Fnt 'Segoe UI' 10 'Regular'
$UI.BtnRefresh = New-Btn 'Refresh' 440 184 88 31 $false

$UI.Chk = New-Object System.Windows.Forms.CheckBox
$UI.Chk.Text = 'Erase everything on this drive'
$UI.Chk.Location = New-Object System.Drawing.Point(32, 226)
$UI.Chk.Size = New-Object System.Drawing.Size(400, 24)
$UI.Chk.ForeColor = $C.Text
$UI.Chk.Font = New-Fnt 'Segoe UI' 9.5 'Regular'

$UI.BtnStart = New-Btn 'Start' 32 260 496 48 $true
$UI.BtnStart.Font = New-Fnt 'Segoe UI Semibold' 12 'Regular'

$UI.LblReady = New-Lbl 'Ready to use' 32 260 330 48 (New-Fnt 'Segoe UI' 18 'Bold') $C.Green
$UI.LblReady.TextAlign = 'MiddleLeft'
$UI.LblReady.Visible = $false

$UI.BtnOk = New-Btn 'OK' 368 260 160 48 $false
$UI.BtnOk.Font = New-Fnt 'Segoe UI' 18 'Bold'
$UI.BtnOk.ForeColor = $C.Purple
$UI.BtnOk.FlatAppearance.BorderColor = $C.Purple
$UI.BtnOk.FlatAppearance.BorderSize = 2
$UI.BtnOk.Visible = $false

$UI.Status = New-Lbl 'Choose an ISO and a USB drive' 32 328 400 22 (New-Fnt 'Segoe UI Semibold' 10 'Regular') $C.Text
$UI.Pct = New-Lbl '0%' 428 322 100 30 (New-Fnt 'Segoe UI Light' 16 'Regular') $C.Text
$UI.Pct.TextAlign = 'MiddleRight'

$UI.Track = New-Object System.Windows.Forms.Panel
$UI.Track.Location = New-Object System.Drawing.Point(32, 358)
$UI.Track.Size = New-Object System.Drawing.Size(496, 6)
$UI.Track.BackColor = $C.Track
$UI.Fill = New-Object System.Windows.Forms.Panel
$UI.Fill.Location = New-Object System.Drawing.Point(0, 0)
$UI.Fill.Size = New-Object System.Drawing.Size(0, 6)
$UI.Fill.BackColor = $C.Accent
$UI.Track.Controls.Add($UI.Fill)

$UI.Stats = New-Lbl '' 32 370 496 18 (New-Fnt 'Segoe UI' 8.5 'Regular') $C.Gray

$UI.BtnPause = New-Btn 'Pause' 32 398 110 32 $false
$UI.BtnRestart = New-Btn 'Restart' 152 398 110 32 $false
$UI.BtnDetails = New-Btn 'Details' 418 398 110 32 $false

$UI.Log = New-Object System.Windows.Forms.RichTextBox
$UI.Log.Location = New-Object System.Drawing.Point(32, 446)
$UI.Log.Size = New-Object System.Drawing.Size(496, 170)
$UI.Log.ReadOnly = $true
$UI.Log.BorderStyle = 'FixedSingle'
$UI.Log.BackColor = $C.White
$UI.Log.Font = New-Fnt 'Consolas' 8.5 'Regular'
$UI.Log.ScrollBars = 'Vertical'
$UI.Log.Visible = $false

foreach ($ctl in @($lblTitle, $lblSub, $lblIso, $UI.IsoBox, $UI.BtnBrowse, $lblUsb, $UI.Combo, $UI.BtnRefresh, $UI.Chk, $UI.BtnStart, $UI.LblReady, $UI.BtnOk, $UI.Status, $UI.Pct, $UI.Track, $UI.Stats, $UI.BtnPause, $UI.BtnRestart, $UI.BtnDetails, $UI.Log)) {
    $f.Controls.Add($ctl)
}

# ------------------------------------------------------------------
# Events
# ------------------------------------------------------------------
$UI.BtnBrowse.Add_Click({
    $dlg = New-Object System.Windows.Forms.OpenFileDialog
    $dlg.Title = 'Select the Windows ISO file'
    $dlg.Filter = 'ISO files (*.iso)|*.iso|All files (*.*)|*.*'
    if ($dlg.ShowDialog() -eq 'OK') { $UI.IsoBox.Text = $dlg.FileName }
})

$UI.BtnRefresh.Add_Click({ Get-UsbList })

$UI.BtnStart.Add_Click({
    if (-not (Validate-Input)) { return }
    Run-Job
})

$UI.BtnPause.Add_Click({
    if (-not $G.Running) { return }
    if ($G.Paused) {
        $G.Paused = $false
        $UI.BtnPause.Text = 'Pause'
        Set-BarColor 'normal'
        $UI.Status.Text = $G.PauseStatus
        Add-Log 'Resumed.'
    } else {
        $G.Paused = $true
        $UI.BtnPause.Text = 'Resume'
        $G.PauseStatus = $UI.Status.Text
        Set-BarColor 'paused'
        $UI.Status.Text = 'Paused'
        Set-Stats ''
        Add-Log 'Paused.' 'warn'
    }
})

$UI.BtnRestart.Add_Click({
    if ($G.Running) {
        $r = [System.Windows.Forms.MessageBox]::Show('Stop the current work and restart everything from the beginning?', '.Xboot', 'YesNo', 'Question')
        if ($r -eq 'Yes') { $G.Abort = 'restart' }
    } else {
        if (-not (Validate-Input)) { return }
        Run-Job
    }
})

$UI.BtnDetails.Add_Click({ Show-Details (-not $UI.Log.Visible) })
$UI.BtnOk.Add_Click({ $G.ForceClose = $true; $UI.Form.Close() })

$UI.Form.Add_FormClosing({
    param($sender, $e)
    if ($G.Running -and (-not $G.ForceClose)) {
        $e.Cancel = $true
        $r = [System.Windows.Forms.MessageBox]::Show('Work is in progress. Stop it and exit?', '.Xboot', 'YesNo', 'Question')
        if ($r -eq 'Yes') { $G.Abort = 'cancel' }
    }
})

$UI.Form.Add_Shown({
    $G.H0 = $UI.Form.ClientSize.Height
    $G.Mg = [int](24 * $UI.Form.CurrentAutoScaleDimensions.Width / 96)
    $G.Shown = $true
    foreach ($bl in @($G.Buf)) { $UI.Log.AppendText($bl + "`r`n") }
    $G.Buf = @()
    Get-UsbList
})

Set-State 'idle'
Add-Log 'Ready. Choose an ISO and a USB drive, then press Start.'
[void]$UI.Form.ShowDialog()
