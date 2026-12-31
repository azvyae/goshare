# Installs GoShare the way a user would, sends it a file from the terminal
# program, accepts it in the window, and removes GoShare again. Pictures of the
# screen and the log go into pictures/.
$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force pictures | Out-Null
Add-Type -AssemblyName System.Windows.Forms, System.Drawing, UIAutomationClient, UIAutomationTypes

function Picture($name) {
    $area = [System.Windows.Forms.SystemInformation]::VirtualScreen
    $image = New-Object System.Drawing.Bitmap $area.Width, $area.Height
    $graphics = [System.Drawing.Graphics]::FromImage($image)
    $graphics.CopyFromScreen($area.Location, [System.Drawing.Point]::Empty, $area.Size)
    $image.Save("$PWD\pictures\$name.png")
}

function Press($button) {
    $button.GetCurrentPattern([System.Windows.Automation.InvokePattern]::Pattern).Invoke()
}

function Check($what, $ok) {
    if (-not $ok) { throw "failed: $what" }
    Write-Host "ok: $what"
}

function WaitFor($what, $seconds, [scriptblock]$ready) {
    for ($i = 0; $i -lt $seconds * 2; $i++) {
        $result = & $ready
        if ($result) { Write-Host "ok: $what"; return $result }
        Start-Sleep -Milliseconds 500
    }
    throw "failed: $what, after $seconds seconds"
}

# Button finds a button in the GoShare window by its label, like a screen reader.
function Button($label) {
    $any = [System.Windows.Automation.TreeScope]
    $name = [System.Windows.Automation.AutomationElement]::NameProperty
    $window = [System.Windows.Automation.AutomationElement]::RootElement.FindFirst($any::Children,
        (New-Object System.Windows.Automation.PropertyCondition $name, 'GoShare'))
    if (-not $window) { return $null }
    $window.FindFirst($any::Descendants, (New-Object System.Windows.Automation.PropertyCondition $name, $label))
}

$log = "$env:LOCALAPPDATA\GoShare\goshare.log"
$dir = "$env:ProgramFiles\GoShare"
try {
    $setup = Get-Item dist\GoShare-*-setup.exe
    $p = Start-Process $setup /S -Wait -PassThru
    Check 'the installer finishes' ($p.ExitCode -eq 0)
    foreach ($f in 'goshare.exe', 'goshare-cli.exe', 'goshare.png', 'THIRD-PARTY.txt') { Check "$f is there" (Test-Path "$dir\$f") }
    Check 'it is in the Start menu' (Test-Path "$env:ProgramData\Microsoft\Windows\Start Menu\Programs\GoShare.lnk")
    Check 'the firewall lets phones in' (@(Get-NetFirewallRule -DisplayName GoShare).Count -eq 2)
    & "$dir\goshare-cli.exe" wifi

    $downloads = "$PWD\received"
    New-Item -ItemType Directory -Force $downloads, "$env:APPDATA\goshare" | Out-Null
    @{ name = 'Test Computer'; visibility = 'visible'; port = 47000; download_dir = $downloads } | ConvertTo-Json | Set-Content "$env:APPDATA\goshare\config.json"
    Start-Process "$dir\goshare.exe"
    WaitFor 'the window opens' 60 { Button 'Choose Files' } | Out-Null
    Start-Sleep 2
    Picture 'open'

    $bytes = New-Object byte[] 5000000
    (New-Object Random 1).NextBytes($bytes)
    [IO.File]::WriteAllBytes("$PWD\holiday.jpg", $bytes)
    $send = Start-Process "$dir\goshare-cli.exe" 'send', '-to', '127.0.0.1:47000', 'holiday.jpg' -PassThru -NoNewWindow
    $accept = WaitFor 'it asks before it saves anything' 30 { Button 'Accept' }
    Start-Sleep 2
    Picture 'asked'
    Press $accept
    WaitFor 'the file arrives' 30 { Test-Path "$downloads\holiday.jpg" } | Out-Null
    Check 'it is the same file' ((Get-FileHash "$downloads\holiday.jpg").Hash -eq (Get-FileHash holiday.jpg).Hash)
    Check 'Windows knows it came from elsewhere' ((Get-Content "$downloads\holiday.jpg" -Stream Zone.Identifier) -contains 'ZoneId=3')
    $send.WaitForExit(20000) | Out-Null
    Start-Sleep 1
    Picture 'received'

    # A second start hands its files to the first.
    $p = Start-Process "$dir\goshare.exe" 'holiday.jpg' -PassThru
    Check 'a second start ends' ($p.WaitForExit(15000) -and $p.ExitCode -eq 0)
    WaitFor 'it goes on to choosing a device' 15 { Button 'Back' } | Out-Null
    Start-Sleep 1
    Picture 'send'
    $all = @(Get-Process goshare)
    Check 'only one is running' ($all.Count -eq 1)

    # Closing the window leaves GoShare running, and it opens again.
    $all[0].CloseMainWindow() | Out-Null
    WaitFor 'the browser part goes away with the window' 20 { -not (Button 'Choose Files') } | Out-Null
    Check 'GoShare stays' (-not $all[0].HasExited)

    # Without a window, the notification is where to accept.
    $send = Start-Process "$dir\goshare-cli.exe" 'send', '-to', '127.0.0.1:47000', 'packaging\windows\goshare.ico' -PassThru -NoNewWindow
    # It is not among the windows that Button can look in, so this uses the
    # mouse: the last button is always in the corner of the screen.
    Start-Sleep 6
    Picture 'notification'
    $area = [System.Windows.Forms.Screen]::PrimaryScreen.WorkingArea
    [System.Windows.Forms.Cursor]::Position = New-Object System.Drawing.Point ($area.Right - 113), ($area.Bottom - 45)
    Start-Sleep -Milliseconds 300
    $mouse = Add-Type -Name Mouse -PassThru -MemberDefinition '[DllImport("user32.dll")] public static extern void mouse_event(uint what, uint x, uint y, uint data, UIntPtr extra);'
    $mouse::mouse_event(2, 0, 0, 0, [UIntPtr]::Zero)
    $mouse::mouse_event(4, 0, 0, 0, [UIntPtr]::Zero)
    WaitFor 'accepting in the notification works' 30 { Test-Path "$downloads\goshare.ico" } | Out-Null
    $send.WaitForExit(20000) | Out-Null
    Start-Process "$dir\goshare.exe"
    WaitFor 'the window opens again' 30 { Button 'Choose Files' } | Out-Null
    Picture 'again'
    Check 'nothing went wrong on the way' (-not (Select-String -Path $log -Pattern 'level=ERROR|panic|fatal error' -Quiet))

    Start-Process "$dir\uninstall.exe" "/S _?=$dir" -Wait
    Check 'nothing is left' (-not (Test-Path "$dir\goshare.exe") -and -not (Get-NetFirewallRule -DisplayName GoShare -ErrorAction SilentlyContinue))
} catch {
    Picture 'failed'
    throw
} finally {
    if (Test-Path $log) { Copy-Item $log pictures\goshare.log; Get-Content $log }
}
