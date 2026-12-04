# Getting started

Version 1.0.0 targets Windows 11 x64. Read `RELEASE_TEST_REPORT.md` before use. The UI is English to match JetFXP 1.0.3.

## Portable

Extract the complete ZIP to a local NTFS folder writable by your account. Leave `JetFXP-Server.portable` next to both executables. Start `JetFXP-Server.exe` without elevation. Configuration is in the sibling `Data` folder; there is no silent AppData fallback. Initially the engine is stopped and has no accounts.

Choose a separate existing NTFS share, Private/Public/Mixed mode, account, protocols and loopback bindings in the wizard. A new password needs at least 12 characters. Public mode creates a read-only guest; never publish a private home directory accidentally. New FTPS-only setups require TLS. Identity generation creates a persistent self-signed ECDSA certificate and/or Ed25519 SSH key. The wizard can save without starting.

Connect JetFXP to the selected address and protocol. Verify the exact SHA-256 identity fingerprint before accepting it. SFTP defaults to port 22, FTP/explicit FTPS to 21, implicit FTPS to 990. Port conflicts are errors; use 2222/2121/9990 for a lab if necessary. Configure the same ports in the client.

**Known client gate:** the original FTPS adapters fail the Linux compatibility run because they do not resume the control TLS session on data sockets. Do not disable session binding. Repeat on native Windows before choosing FTPS for actual use.

## Accounts and permissions

Users → Add/Edit: account identity, home/virtual mounts, protocol permissions, authorized public keys, limits and IP rules. Copy creates a disabled account without reusable credentials. Delete removes the account configuration and leaves shared files untouched. Guest login aliases are `anonymous` and `ftp`.

Directory Access previews effective rights and their source. Each right is Allow/Deny/Inherit; missing permission denies access. A user rule overrides a group rule for that right, longest matching path wins within a layer, Deny wins a tie. Ancestor traversal is also required. Configure `/` as the home mount; additional mounts are explicit virtual subdirectories. The engine account must also have the corresponding NTFS permissions.

Transfers use bounded buffers and 64-bit offsets. Client `.part` files are ordinary files: interrupted uploads remain available for resume and consume quota. The server does not silently publish or delete them. Concurrent writes/rename/delete conflicts are rejected. CHMOD, link creation and cross-mount rename are unsupported.

## Installed service

Run the unsigned setup. The service option uses `NT SERVICE\JetFXP-Server`, never LocalSystem. Program files go to `%ProgramFiles%\JetFXP-Server`; state goes to `%ProgramData%\JetFXP-Server`. The installing local account is recorded as operator. Domain/Microsoft-account operators have not been qualified and are not supported in this build.

Grant the service identity access **only to the intended share folder**, using Windows folder security. Read/list permissions suffice for read-only shares; uploads need the additional write/delete permissions required by your policy. Do not grant access to a drive root. Closing the GUI leaves the service running. In portable mode the GUI asks whether to keep the engine running or stop it; Windows sign-out ends a user process.

Settings → Startup controls listener autostart and the service start mode or the portable user's own HKCU Run entry. Moving a portable folder requires disabling/re-enabling its sign-in startup entry. For a new installation, the explicit installer autostart selection is transferred to the engine through a one-time startup intent. Setup still requires deliberate account/listener configuration before any network service is started. Existing upgrade state and startup preferences are retained.

## LAN, NAT and firewall

Bind a concrete LAN address or deliberately choose all IPv4/IPv6 interfaces. IPv4 and IPv6 use separate sockets. The default passive range is TCP 50000–50100. Forward the control ports and passive range only when deliberate public access is required. IPv6 needs firewall rules; do not assume IPv4 NAT rules apply. CGNAT may prevent inbound IPv4.

No firewall rule is opened automatically. Review the helper first, then in elevated PowerShell:

```powershell
./configure-firewall.ps1 -DataDir 'C:\Path\JetFXP-Server\Data' -EnginePath 'C:\Path\JetFXP-Server\JetFXP-Server.Engine.exe' -WhatIf
# Repeat without -WhatIf after reviewing. Private profile is the default.
```

`-PublicProfile` explicitly adds Public profile coverage. The helper replaces only `JetFXP-Server-*` rules and restricts them to the chosen executable/ports. Configure a public PASV IPv4 manually and LAN CIDRs for local responses. EPSV supplies only a port. No automatic external IP or router discovery occurs.

## Direct FXP

Enable FXP globally and for an authenticated account or its group. Add separate Active destination CIDR+port-range and Passive source CIDR entries. Use two different private hosts, plain FTP and IPv4. The client opens only control connections; the source connects to the target's passive data port. FXP remains off by default and is prohibited for guests/TLS/IPv6. The two-host 1-GiB acceptance run is still open.

Activity allows confirmed Disconnect and Abort transfer. Pause display affects the UI only. Log export can contain user names, client IPs and virtual paths; review before sharing.

## Administration and recovery

Settings → Listeners → Test bindings temporarily opens and releases configured sockets while the server is stopped. It takes no protocol connections. Listener changes require confirmation and validate before restart; account/group/logging changes apply without restarting listeners. Disabling a group denies its members.

Settings → Logging configures file size, retained archives and explicit Debug logging. Logs filter by level, user, session, protocol and search; exports warn about private paths. Activity shows idle time, transfer IDs and FXP role/peer. The status bar shows aggregate upload/download KiB/s.

A corrupt configuration enters a dedicated recovery screen. Restore a validated previous snapshot or encrypted configuration backup; the damaged original is retained, and autostart/listeners stay stopped. See BACKUP_RESTORE.md. Setup offers optional firewall rules; Public networks require separate explicit confirmation. Uninstall retains application data unless its deletion checkbox and confirmation are accepted; shared files are always retained.
