# Runs the real program on Windows beside a stand-in for Rig Trace.
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Windows.Forms, System.Drawing
Add-Type @'
using System; using System.Runtime.InteropServices;
public struct R { public int L, T, Rt, B; }
public static class W {
 [DllImport("user32.dll", CharSet=CharSet.Unicode)] public static extern IntPtr FindWindow(string c, string t);
 [DllImport("user32.dll")] public static extern bool GetWindowRect(IntPtr h, out R r);
 [DllImport("user32.dll")] public static extern bool IsWindowVisible(IntPtr h);
 [DllImport("user32.dll")] public static extern bool ShowWindow(IntPtr h, int c);
 [DllImport("user32.dll")] public static extern bool SetWindowPos(IntPtr h, IntPtr a, int x, int y, int w, int t, uint f);
 [DllImport("user32.dll")] public static extern IntPtr SetWindowLongPtr(IntPtr h, int i, IntPtr v);
 [DllImport("user32.dll")] public static extern IntPtr GetWindowLongPtr(IntPtr h, int i);
 [DllImport("user32.dll")] public static extern bool PostMessage(IntPtr h, uint m, IntPtr w, IntPtr l);
}
'@
$dir = "$env:RUNNER_TEMP\app"; New-Item -Force -ItemType Directory $dir | Out-Null
go build -ldflags "-H windowsgui -X main.version=99.0.0 -X main.repo=$env:GITHUB_REPOSITORY" -o "$dir\Pitboard for Rig Trace.exe" .
go build -ldflags "-H windowsgui" -o "$dir\RigTrace.exe" ./standin
# build the stand-in into the program the way a real copy carries Rig Trace Lite. The one left beside it plays the full version.
$app = [IO.File]::ReadAllBytes("$dir\Pitboard for Rig Trace.exe"); $lite = [IO.File]::ReadAllBytes("$dir\RigTrace.exe")
$sha = [Security.Cryptography.SHA256]::Create().ComputeHash($lite)
$fs = [IO.File]::Create("$dir\Pitboard for Rig Trace.exe")
foreach ($part in $app, $lite, $sha, [BitConverter]::GetBytes([uint64]$lite.Length), [Text.Encoding]::ASCII.GetBytes('PBRIGTR1')) { $fs.Write($part, 0, $part.Length) }
$fs.Close()
$script:bad = 0
function Check($what, $ok) { if ($ok) { "ok    $what" } else { "FAIL  $what"; $script:bad++ } }
function Rect($h) { $r = New-Object R; [void][W]::GetWindowRect($h, [ref]$r); $r }
function Shot($n, $x, $y, $w, $h) { $b = New-Object Drawing.Bitmap $w, $h; $g = [Drawing.Graphics]::FromImage($b); $g.CopyFromScreen($x, $y, 0, 0, $b.Size); $m = New-Object IO.MemoryStream; $b.Save($m, [Drawing.Imaging.ImageFormat]::Png); "SHOT $n " + [Convert]::ToBase64String($m.ToArray()) }
$p = Start-Process "$dir\Pitboard for Rig Trace.exe" -ArgumentList '-demo' -PassThru
Start-Sleep 4
$rig = [W]::FindWindow('RigTraceOnlyWindow', [NullString]::Value); $me = [W]::FindWindow('PitboardForRigTrace', [NullString]::Value)
Check 'starts the built-in Rig Trace Lite' ($rig -ne 0 -and @(Get-Process RigTrace-Lite -ErrorAction SilentlyContinue).Count -eq 1)
Check 'leaves the full Rig Trace alone' (@(Get-Process RigTrace -ErrorAction SilentlyContinue).Count -eq 0)
Check 'unpacked copy is identical' ((Get-FileHash "$env:APPDATA\Pitboard for Rig Trace\RigTrace-Lite.exe").Hash -eq (Get-FileHash "$dir\RigTrace.exe").Hash)
Check 'opens its strip' ($me -ne 0)
$a = Rect $rig; $b = Rect $me
"rig $($a.L),$($a.T),$($a.Rt),$($a.B)  strip $($b.L),$($b.T),$($b.Rt),$($b.B)"
Check 'attached just underneath at the same width' ($b.L -eq $a.L -and $b.Rt -eq $a.Rt -and $b.T -eq $a.B + 8)
Check 'visible' ([W]::IsWindowVisible($me))
Shot 'start' 180 300 520 120
for ($i = 0; $i -lt 30; $i++) { Start-Sleep 1; if ($i % 6 -eq 5) { Shot "race$i" 180 300 520 120 } }
[void][W]::SetWindowPos($rig, 0, 100, 60, 720, 285, 0x14); Start-Sleep 1
$a = Rect $rig; $b = Rect $me
Check 'follows a move and resize' ($b.L -eq 100 -and $b.Rt -eq 820 -and $b.T -eq $a.B + 12 -and ($b.B - $b.T) -eq 93)
Shot 'large' 80 40 760 420
[void][W]::ShowWindow($rig, 0); Start-Sleep 2
Check 'demo shows both overlays together' ([W]::IsWindowVisible($rig) -and [W]::IsWindowVisible($me))
$ex = [W]::GetWindowLongPtr($rig, -20).ToInt64()
[void][W]::SetWindowLongPtr($rig, -20, [IntPtr]($ex -bor 0x20)); Start-Sleep 1
Check 'copies the click-through lock' (([W]::GetWindowLongPtr($me, -20).ToInt64() -band 0x20) -ne 0)
$p.Refresh()
$cpu = $p.TotalProcessorTime.TotalSeconds; Start-Sleep 10; $p.Refresh()
"memory $([math]::Round($p.PrivateMemorySize64/1MB,1)) MB private, $([math]::Round($p.WorkingSet64/1MB,1)) MB working set; processor $([math]::Round(($p.TotalProcessorTime.TotalSeconds-$cpu)*10,2))% of one core"
Rename-Item "$dir\Pitboard for Rig Trace.exe" 'Pitboard for Rig Trace.exe.old'
[void][W]::PostMessage($me, 0x312, 1, 0); Start-Sleep 1
Check 'hides with the shortcut' (-not [W]::IsWindowVisible($me))
[void][W]::PostMessage($me, 0x312, 1, 0); Start-Sleep 1
Check 'comes back with the shortcut' ([W]::IsWindowVisible($me))
Check 'can be replaced while running' (Test-Path "$dir\Pitboard for Rig Trace.exe.old")
Check 'still running' (-not $p.HasExited)
[void][W]::PostMessage($rig, 0x10, 0, 0); Start-Sleep 6; $p.Refresh()
Check 'closes when Rig Trace closes' ($p.HasExited)

# Second start: the stand-in always opens at 200,150, so being back at 100,60 is Pitboard remembering.
$cfg = "$env:APPDATA\Pitboard for Rig Trace\settings.json"
$exe = "$dir\Pitboard for Rig Trace.exe"; Rename-Item "$exe.old" 'Pitboard for Rig Trace.exe'
function Again { $script:p = Start-Process $exe -ArgumentList '-demo' -PassThru; Start-Sleep 5
  $script:rig = [W]::FindWindow('RigTraceOnlyWindow', [NullString]::Value); $script:me = [W]::FindWindow('PitboardForRigTrace', [NullString]::Value) }
function Procs { (Get-Process | Where-Object { $_.Path -like "*Pitboard*" -or $_.Name -like 'RigTrace*' } | ForEach-Object { "$($_.Name)#$($_.Id)" }) -join ' ' }
function Stop-Both { $was = Procs; [void][W]::PostMessage($script:rig, 0x10, 0, 0); Start-Sleep 7; Write-Host "closing: $was -> $(Procs) (rig window $($script:rig))" }
Again; $a = Rect $rig; $b = Rect $me
"rig $($a.L),$($a.T)  strip $($b.L),$($b.T)"
Check 'puts Rig Trace back where it was' ($a.L -eq 100 -and $a.T -eq 60)
Check 'strip is locked underneath it' ($b.L -eq 100 -and $b.T -eq $a.B + 8)
Stop-Both
$j = Get-Content $cfg -Raw | ConvertFrom-Json; $j.dock = 'free'; $j.x = 300; $j.y = 500; $j | ConvertTo-Json | Set-Content $cfg -Encoding ascii
"before: " + ((Get-Content $cfg -Raw) -replace '\s+', '')
Again; $b = Rect $me
"running: $(Procs)"
"after: " + ((Get-Content $cfg -Raw) -replace '\s+', '')
"strip $($b.L),$($b.T),$($b.Rt),$($b.B)  screen $([Windows.Forms.SystemInformation]::VirtualScreen)"
Check 'unlocked strip opens where it was dragged' ($b.L -eq 300 -and $b.T -eq 500)
[void][W]::SetWindowPos($rig, 0, 40, 30, 0, 0, 0x15); Start-Sleep 3; $b = Rect $me
Check 'unlocked strip stays put when Rig Trace moves' ($b.L -eq 300 -and $b.T -eq 500)
Stop-Both
Again; $a = Rect $rig
Check 'remembers the new place too' ($a.L -eq 40 -and $a.T -eq 30)
Stop-Both
$v = Get-ChildItem "$env:APPDATA\Pitboard for Rig Trace\voices\*.pbv"
$v | ForEach-Object { "voice $($_.Name) $([math]::Round($_.Length/1MB,1)) MB" }
Check 'downloads its own voices' ($v.Count -ge 2)
'--- log'; Get-Content "$env:APPDATA\Pitboard for Rig Trace\log.txt"
if ($script:bad) { exit 1 }
