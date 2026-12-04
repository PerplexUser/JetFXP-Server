# Requirements traceability — 1.0.0

Source: `reference/Pflichtenheft.md`. Current evidence: `docs/evidence/v1.0.0/`. Implementation and executed acceptance are distinct. Native Windows operation is assumed on explicit user instruction; unexecuted tests are not marked passed.

| Requirement | Implementation | Verification / target assumption |
|---|---|---|
| F-01 lifecycle | All-bind rollback, graceful stop, nonblocking status snapshots, Start/Stop/Restart/Shutdown | Lifecycle/status/recovery tests; SCM/native UI assumed |
| F-02 protocols | FTP, explicit/implicit FTPS, SFTP, mandatory TLS data binding | TLS 1.2/1.3, SFTP and 5-GiB checks; original-client Windows FTPS assumed |
| F-03 network | Separate tcp4/tcp6, PASV/PORT/EPSV/EPRT, passive range and manual NAT | IPv4/IPv6 transfers; NAT lab unexecuted |
| F-04 Direct FXP | Global/user/group opt-in, directional peers/ports, protected-target rejection, shared IO | Policy tests; real two-private-host capture unexecuted |
| F-05 modes | Private/Public/Mixed, read-only guest defaults, no SFTP guest | Authentication/policy tests; native mode matrix assumed |
| F-06 users | CRUD/copy/disable/password reset, Argon2id, SSH public keys | KDF/auth tests, concurrent success and failed-attempt ban |
| F-07 groups/rights | Group disable denies members; tri-state inheritance, mounts, effective-rights UI | Shared policy tests; native operation matrix assumed |
| F-08 files | Root-relative IO, 64-bit offsets, append, partial resume, rename, bounded listing | Large-file/hash tests and interrupted SFTP resume |
| F-09 monitoring | Sessions, TLS, idle/transfer ID, rates, FXP role/peer, abort/disconnect | Engine tests and ten-transfer load; native GUI assumed |
| F-10 logging | Bounded events, configurable rotation, Debug opt-in, filters and exports | Rotation/metadata tests; native filter/export UX assumed |
| F-11 limits | Sessions/transfers, bans, fair global/user buckets, quota/reservations, stall timers | 31-second bandwidth, cancellation, quota and timeout tests |
| F-12 identities | TLS PEM generation/import, Ed25519/OpenSSH import, fingerprints, DPAPI | Protocol/key tests and cross-build; DPAPI assumed |
| F-13 distribution | x64 engine, self-contained GUI, ZIP/setup/source/checksums/notices | Built/inspected; clean Windows VM assumed |
| F-14 startup | Virtual-account SCM service, explicit boot/sign-in startup, tray, portable shutdown | Implemented; boot/logoff/upgrade unexecuted |
| F-15 persistence | Atomic revisioned snapshot, backup, recovery-only administration, validated restore | Recovery/revision tests; native crash injection unexecuted |
| F-16 appearance | Client palette/artwork, English resources, native controls, About/version | Build/resource inspection; real screenshots/DPI assumed |
| F-17 SOLL commands | SHA-256 HASH, MFMT; unsupported POSIX operations rejected | HASH/ASCII tests; timestamp implementation retained |
| F-18 setup | Five-page wizard, stopped loopback defaults, identities, bind-only test, help | Defaults/contracts tests; native wizard/bind usability assumed |
| Q-01 Windows x64 | asInvoker GUI, portable user process, virtual service identity | Cross-build; native standard-user behavior assumed |
| Q-02 responsiveness | Async IPC/polling, status during stop, bounded logs, streaming | Status/load tests; native UI p95 unexecuted |
| Q-03 memory | Bounded transfer buffers, paged listing, cached quota with rescans | 5-GiB transfers; native working-set budgets unexecuted |
| Q-04 credentials/IPC | Argon2id 64 MiB/3/1, two KDF workers, DPAPI, local ACL/first-instance pipe | KDF/contracts tests; native SID/DPAPI unexecuted |
| Q-05 isolation | Shared path policy, NT root-relative handles, reject links/protected roots | Linux negative tests; native replacement-race proof unexecuted |
| Q-06 defaults | No credentials, FXP/autostart/firewall opt-in, explicit listener start | Golden fixtures and installer selection inspection |
| Q-07 failures | Partial retention, quota locks, failed Close propagation, atomic config/recovery | Regression/interrupted SFTP tests; disk-full/power-loss unexecuted |
| Q-08 provenance | Pinned inputs, lockfiles, source inventory, SBOM, checksums | Build/verification; no byte-identical rebuild claim |
| Q-09 accessibility | PerMonitorV2, named native controls, keyboard actions, resizable panes | Implemented; native accessibility unexecuted |
| Q-10 offline | No telemetry/cloud account/updater/IP lookup/router automation | Source inspection; native packet observation unexecuted |
| Q-11 evidence | Actual results separated from unexecuted assumptions | Requested 1.0.0 version; no all-green native acceptance claim |
| Q-12 SOLL packages | Compression, own-file inventory, rollback, data retention/deletion opt-in | Package/script inspection; native lifecycle assumed |

Optional encrypted full-identity backup, RSA host-key generation, source port 20, PFX input and POSIX CHMOD are not release features. PEM satisfies the certificate-import alternative. See KNOWN_LIMITATIONS.md for external quota reconciliation and platform limits.
