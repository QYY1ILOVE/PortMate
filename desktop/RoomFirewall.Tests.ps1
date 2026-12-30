# Offline simulation. Refuse an elevated test run. No Windows networking cmdlets.
$ErrorActionPreference = 'Stop'
$identity = [Security.Principal.WindowsIdentity]::GetCurrent()
if ([Security.Principal.WindowsPrincipal]::new($identity).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { throw 'Run without elevation' }
$engineId = 123
$session = [guid]::NewGuid().ToString('N')
$digest = 'mock'
$fake = [pscustomobject]@{ProcessName=('PortMate-'+$session);Path='fixture.exe';HasExited=$false}
$called = [Collections.Generic.List[string]]::new()
$state = @{step=0;port=12345;profile='Private'}
function Get-Process { $fake }
function Get-FileHash { @{Hash='mock'} }
function Get-NetTCPConnection {
    if ($state.step -ne 4) { @{LocalPort=$state.port;LocalAddress='2001:db8::1'} }
}
function Get-NetIPAddress { @{InterfaceIndex=2} }
function Get-NetConnectionProfile { @{NetworkCategory=$state.profile} }
function New-NetFirewallRule {
    if ($next.Program -ne 'fixture.exe' -or $next.Protocol -ne 'TCP' -or
        $next.LocalPort -ne $state.port -or $next.Direction -ne 'Inbound' -or
        $next.Profile -ne $state.profile -or $next.LocalAddress -ne '2001:db8::1' -or
        $next.PolicyStore -ne 'ActiveStore') {throw 'incorrect scope'}
    $called.Add('add'+$next.LocalPort)
}
function Remove-NetFirewallRule {
    param($PolicyStore,$Name)
    if ($PolicyStore -ne 'ActiveStore') { throw 'wrong store' }
    $called.Add('del'+$Name.Split('-')[-1])
}
function Start-Sleep {
    $state.step++
    switch ($state.step) {
        1 { if ($called.Count) {throw 'unapproved room'}; [void]$first.Set() }
        2 { if ($called.Count -ne 1){throw 'missing rule'}; $state.profile='Public' }
        3 { if ($called.Count -ne 2){throw 'profile changed'}; [void]$first.Reset() }
        4 { $state.port=45678; $state.profile='Public' }
        5 { if ($called.Count -ne 2) {throw 'unexpected rule'}; [void]$second.Set() }
        6 { $fake.HasExited=$true }
        default { throw 'loop did not exit' }
    }
}
$first = [Threading.EventWaitHandle]::new($false,'ManualReset',('Local\PortMate-'+$session+'-12345'))
$second = [Threading.EventWaitHandle]::new($false,'ManualReset',('Local\PortMate-'+$session+'-45678'))
$original = $env:PSModulePath
try {
    & "$PSScriptRoot\RoomFirewall.ps1"
    if (($called -join ',') -ne 'add12345,del12345,add45678,del45678') { throw "unexpected sequence $called" }
    Write-Output "Firewall mock passed: $called"
} finally {
    $first.Dispose()
    $second.Dispose()
    $env:PSModulePath=$original
}
