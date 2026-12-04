# ADR 001 — separate native administration and protocol engine

Status: implemented architecture for 1.0.0. Updated 2026-11-30. Windows 11 operation is assumed on explicit user instruction; native feasibility/security tests remain unexecuted. See the current release test report.

The requested architecture is retained: WinForms/.NET 10 administrator process, Go protocol service, local authenticated named pipe. A web UI, embedded client server emulation and proprietary server components were not introduced. The unchanged JetFXP 1.0.3 adapters are separate test consumers, not product dependencies.

| Component | Pinned input | Reason / evidence |
|---|---|---|
| Desktop | SDK 10.0.404; runtime packs 10.0.15 | Same native toolkit and palette as the supplied client; Windows cross-publish and contract tests. Native visual/DPI gate open. |
| Engine | Go 1.27.4 | Standard TLS, bounded streaming, maintained SSH library, Windows SCM integration. Native build cross-compiled; Linux tests run. |
| FTP/FTPS | ftpserverlib v0.33.1 plus local patch | Real control/data server. Small session-policy hooks, strict raw-path checks, transfer deadlines, SHA-256 FEAT fix and eager empty-stream TLS handshake. |
| SFTP | pkg/sftp v1.13.12 plus raw-path patch; x/crypto v0.59.0 | Server subsystem handlers reuse common policy/storage; no shell or forwarding. Password/key tests. |
| Windows | x/sys v0.50.0; go-winio v0.6.4 | Relative NT file opens, DPAPI, service and local ACL pipe; native tests pending. |
| Installer | NSIS 3.13, amd64-unicode, zlib | Open-source compiler and zlib-licensed distributed stub. Compiler GPL does not relicense generated installer; full upstream notices preserved. Installer runtime not tested here. |

## Security decisions

The upstream FTP API did not provide all per-session hooks required by the spec. A local MIT-compatible fork checks active destination IP/port **before dialing**, passive source IP **before accepting data**, and every raw command path before library normalization. Global `IPMatchDisabled` is not used as an FXP bypass. Control-session-specific TLS ticket keys plus `DidResume` bind data TLS to its authenticated control session. A zero-byte transfer performs a TLS handshake before successful completion.

The original JetFXP FTPS adapters, FluentFTP 55.1.0 using .NET SslStream/TLS 1.2, fail the Linux run with `DataTLSRejected`; independent Python/OpenSSL clients explicitly reusing the control session pass TLS 1.2 and 1.3. Native Schannel behavior is unproven. Maintainer guidance also documents SslStream resumption limitations: https://github.com/robinrodricks/FluentFTP/wiki/Troubleshooting and https://github.com/robinrodricks/FluentFTP/wiki/FTPS-Connection-using-GnuTLS . These sources explain a possible platform cause; the local failure is established by the captured test, not inferred from documentation.

**No security downgrade or client modification was made.** If native Windows also fails, a decision is required before changing the FTPS security contract or the separately owned client. Native exact-client FTPS acceptance remains unexecuted. SFTP and plain FTP passed the exact adapter round trip.

Go `os.Root` alone permits some in-root symlinks and does not satisfy the blanket reparse prohibition. Windows storage therefore uses `NtCreateFile` relative to an already opened root, `OBJ_DONT_REPARSE`, reparse attributes/linkcount checks, handle-relative rename/delete and restricted sharing. Linux `openat2` is test support only. Native concurrent reparse/hardlink attacks are an explicit release blocker, not inferred safe from compilation.

DPAPI is CurrentUser for portable, machine scope with restrictive ACL for the low-privilege virtual service account. The authorized local operator is intentionally an administrator of this server's state. Validated corrupt-config GUI recovery is implemented; full portable identity backups remain optional and unsupported.

## Measured evidence and boundaries

`docs/evidence` contains actual Go/contract/build/protocol results. TCP IPv4/IPv6 tests run in the sandbox through a build-tagged test host because Unix-domain administration sockets are prohibited here. Production code has no TCP admin endpoint. The Linux host neither proves Windows named-pipe authentication nor DPAPI/SCM behavior.

The current matrix exercises 5-GiB transfers, SFTP interrupted resume, ten concurrent 1-GiB downloads and a 31-second bandwidth measurement. These do not replace native Windows resource budgets. The exact Direct-FXP client command sequence passes with two loopback control sessions; because the peer equals the control IP, this is ordinary data-peer policy and **not** the required foreign-peer two-host FXP acceptance. Native Windows, two-host capture, installer lifecycle and UI timings remain unexecuted.

## Local fork maintenance

Upstream source and original licenses are retained under `engine/third_party`. `docs/upstream-patches` records the changes against the pinned upstream trees. Upgrades require reapplying/reviewing those patches and rerunning protocol, peer-policy, path and negative tests. The server advertises SHA-256 HASH/MFMT and POSIX rename only for implemented paths; CHMOD/link operations return unsupported.
