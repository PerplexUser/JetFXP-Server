# Security policy

Windows 11 security behavior is an explicitly accepted target assumption for version 1.0.0; native NTFS/DPAPI/SCM/IPC checks were not executed on the Linux build host. Read `docs/RELEASE_TEST_REPORT.md` for evidence boundaries. No independent security certification is claimed.

Report a suspected vulnerability using a contact route published by the project owner at https://www.perplex.click. No dedicated security mailbox or response SLA has been confirmed. Do not include passwords, private keys, live file contents or unredacted logs in public reports.

## Enforced design

- The desktop never handles file-transfer data. Only the engine opens protocol listeners. No TCP administration service exists.
- Windows administration uses a local-only, first-instance named pipe, restrictive DACL and caller token inspection. The GUI checks the owning engine process path. Native unauthorized-SID/squatting/remote tests remain mandatory.
- Fresh instances have no users, no listener autostart, no FXP and no firewall change. Public/guest accounts require explicit configuration; guest SFTP and guest FXP are rejected.
- Argon2id: 64 MiB, three passes, parallelism one, random 16-byte salt, 32-byte output. Two concurrent KDF workers, bounded login throttling, constant-time hash comparison. Passwords never enter persistent config or logs in plaintext.
- Private identities use Windows DPAPI, CurrentUser for portable and machine scope plus directory ACL for the virtual service account. DPAPI does not make a stolen machine/account trustworthy.
- TLS 1.2/1.3 only; no CCC, no PROT C, no cleartext fallback. FTPS data connections must resume the exact control session's ticket-key context. An incompatible client is rejected, not silently downgraded.
- SSH exposes only the `sftp` subsystem, one channel per connection. No shell, exec, PTY, SCP, agent/X11/TCP forwarding. Modern algorithms come from x/crypto/ssh.
- All protocols share the same virtual path, rights, quotas and conflict locks. Windows file operations use root-relative NT handles with reparse rejection; multi-link regular files are rejected. This implementation is **not a completed Windows isolation proof**.
- Direct FXP only for plain FTP over IPv4, global/account-or-group permission and directional peer allowlists. Unrelated peers, privileged ports and sensitive address classes are denied. Ordinary same-control-peer data connections remain ordinary FTP.

## Scope and residual risks

Authorized local administrators/operators can change server configuration; protecting against a malicious machine administrator is outside the design. Shared folders must not be writable by unrelated local users. Concurrent external file/hardlink manipulation, very large directories, quota rescanning and denial-of-service resource bounds still require native stress/race verification. Private keys are not automatically transferable to another account or computer.

Linux backends and the tagged TCP test host exist only for development evidence. Linux identity storage is deliberately a test fixture and is **not** a supported secure product. Only the Windows executables are distributed as runnable product artifacts.

No telemetry, update check, UPnP, NAT-PMP or external public-IP lookup is implemented. Firewall changes require running the explicit helper or independent Windows administration.
