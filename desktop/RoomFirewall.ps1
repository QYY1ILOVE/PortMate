# Invoked only by the room host after confirmation. Parameters are integers
# provided by the desktop app. Resolve addresses and executable from Windows.
$ErrorActionPreference = 'Stop'
$ruleName = 'PortMate-Room-' + $engineId + '-' + $port
$created = $false
try {
    $engine = Get-Process -Id $engineId
    if ($engine.ProcessName -notmatch '^PortMate-[0-9a-f]{32}$') { throw 'Unexpected process' }
    $listen = @(Get-NetTCPConnection -State Listen -OwningProcess $engineId -LocalPort $port)
    if ($listen.Count -ne 1 -or $listen[0].LocalAddress -notmatch '^[23][0-9a-f]{3}:') { throw 'No IPv6 room' }
    $address = $listen[0].LocalAddress
    $iface = Get-NetIPAddress -IPAddress $address -AddressFamily IPv6
    $network = Get-NetConnectionProfile -InterfaceIndex $iface.InterfaceIndex
    $profile = [string]$network.NetworkCategory
    if ($profile -eq 'DomainAuthenticated') { $profile = 'Domain' }
    if ($profile -notin 'Public','Private','Domain') { throw 'Unknown profile' }
    $params = @{
        PolicyStore='ActiveStore'
        Name=$ruleName
        DisplayName=$ruleName
        Direction='Inbound'
        Action='Allow'
        Program=$engine.Path
        LocalAddress=$address
        LocalPort=$port
        Protocol='TCP'
        Profile=$profile
        Enabled='True'
    }
    New-NetFirewallRule @params | Out-Null
    $created = $true
    $end = [DateTime]::UtcNow.AddHours(4)
    while ([DateTime]::UtcNow -lt $end -and !$engine.HasExited) {
        Start-Sleep -Seconds 3
        if (!(Get-NetTCPConnection -OwningProcess $engineId -State Listen -LocalPort $port -LocalAddress $address -ErrorAction SilentlyContinue)) { break }
    }
} finally {
    if ($created) { Remove-NetFirewallRule -PolicyStore ActiveStore -Name $ruleName }
}
