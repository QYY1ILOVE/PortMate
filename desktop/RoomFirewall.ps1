# Inputs are the engine PID, embedded SHA-256 and a per-launch GUID.
# No command, path, address or port is supplied by the unprivileged UI.
$ErrorActionPreference = 'Stop'
$env:PSModulePath = "$PSHOME\Modules"
$engine = Get-Process -Id $engineId
if ($engine.ProcessName -notmatch '^PortMate-[0-9a-f]{32}$' -or
    (Get-FileHash -LiteralPath $engine.Path -Algorithm SHA256).Hash -ne $digest) { throw 'Unexpected process' }

function Get-ApprovedRoom {
    $listeners = @(Get-NetTCPConnection -State Listen -OwningProcess $engineId -ErrorAction SilentlyContinue |
        Where-Object { $_.LocalAddress -match '^[23][0-9a-f]{3}:' -and $_.LocalPort -ge 1024 })
    if ($listeners.Count -ne 1) { return }
    $port = [int]$listeners[0].LocalPort
    $address = $listeners[0].LocalAddress
    $gate = $null
    try {
        $name = 'Local\PortMate-' + $session + '-' + $port
        $gate = [Threading.EventWaitHandle]::OpenExisting($name)
        if (!$gate.WaitOne(0)) { return }
    } catch { return } finally { if ($gate) { $gate.Dispose() } }
    $iface = @(Get-NetIPAddress -IPAddress $address -AddressFamily IPv6 -ErrorAction SilentlyContinue)
    if ($iface.Count -ne 1) { return }
    $network = @(Get-NetConnectionProfile -InterfaceIndex $iface[0].InterfaceIndex -ErrorAction SilentlyContinue)
    if ($network.Count -ne 1) { return }
    $profile = [string]$network[0].NetworkCategory
    if ($profile -eq 'DomainAuthenticated') { $profile = 'Domain' }
    if ($profile -notin 'Public','Private','Domain') { return }
    $name = 'PortMate-Room-' + $engineId + '-' + $port
    return @{
        PolicyStore='ActiveStore'
        Name=$name
        DisplayName=$name
        Direction='Inbound'
        Action='Allow'
        Program=$engine.Path
        LocalAddress=$address
        LocalPort=$port
        Protocol='TCP'
        Profile=$profile
        Enabled='True'
    }
}

$current = $null
try {
    $approved = $null
    while (!$engine.HasExited) {
        $next = Get-ApprovedRoom
        # Do not silently extend an existing approval to another network profile.
        if (!$next) { $approved = $null }
        elseif (!$approved -or $approved.Name -ne $next.Name) { $approved = $next }
        elseif ($approved.Profile -ne $next.Profile -or $approved.LocalAddress -ne $next.LocalAddress) { $next = $null }
        if ($current -and (!$next -or $current.Name -ne $next.Name -or
            $current.LocalAddress -ne $next.LocalAddress -or $current.Profile -ne $next.Profile)) {
            Remove-NetFirewallRule -PolicyStore ActiveStore -Name $current.Name
            $current = $null
        }
        if ($next -and !$current -and !$engine.HasExited) {
            New-NetFirewallRule @next | Out-Null
            $current = $next
        }
        Start-Sleep -Seconds 2
    }
} finally {
    if ($current) { Remove-NetFirewallRule -PolicyStore ActiveStore -Name $current.Name }
}
