# Troubleshooting

| Symptom | Action |
|---|---|
| Engine unavailable | Check that both EXEs are in the same folder, the portable marker exists for ZIP use, Data is writable NTFS, and another instance is not holding the lock. Refresh reconnects; it never simulates status. |
| Service won't start | Check the Windows service error and Data ACL. Use the local operator account selected at installation. First-run setup and share NTFS grants are still required. |
| Bind error | Check the specified IP exists and the port is unused; OpenSSH/IIS/another FTP server may already own it. The engine rolls back other newly opened listeners. |
| FTPS data TLS rejected | The data socket did not resume its exact control TLS session. This is the observed original-client Linux blocker. Use the native Windows acceptance harness; do not disable TLS or peer binding to conceal it. |
| Login rejected | Check account enabled/protocol mode, credentials, allowed keys, CIDRs and login throttling. Guest is never an SFTP account. |
| Permission denied | Check virtual rights, ancestor traversal and NTFS permissions. ADS, DOS devices, reparse points, hardlinks, mountpoint deletion and protected directories are rejected. |
| Upload stops | Check quota, free space, write conflicts, rate/timeouts and logs. Partial files remain for resume. Never infer success from a preliminary 150 reply. |
| Listing works locally but not from LAN | Check passive port range, firewall, binding and configured PASV address/LAN CIDRs. EPSV is preferred for IPv6. |
| Fingerprint changed | Stop and verify the new identity independently. Do not automatically accept it. DPAPI migration or explicit regeneration can change identity. |
| Data moved to a different machine | DPAPI-protected secrets are not automatically portable. See BACKUP_RESTORE.md. |
| Log warning | Check the protected log directory and free disk space. Logging uses a bounded 5,000-event ring and 10 MiB × five retained files. |
| SmartScreen warning | This build is unsigned. Verify its SHA-256 manifest and source; no signing/reputation claim is made. |

Reproduce defects with synthetic accounts and temporary shares. Record build version, Windows build, operation, expected/actual behavior and redacted events. Do not send passwords, key files or production directory contents.
