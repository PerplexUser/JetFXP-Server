# JetFXP-Server 1.0.0 — release test report

Date: **2026-11-30**. Requested version: **1.0.0**, without `dev`.

## Release decision

The user explicitly instructed: “Gehe davon aus das es unter Windows 11 funktioniert und stelle es fertig.” This delivery therefore accepts Windows 11 operation as the requested target assumption. **This is not a claim of complete executed Pflichtenheft acceptance.** No client code was modified or bundled. The current attachment was an earlier checkpoint; final fixes and tests were restored in this build workspace.

Build host: Linux x86_64. Go 1.27.4; .NET SDK 10.0.404, Windows runtime packs 10.0.15; NSIS 3.13. Toolchain archive digests were verified against pinned official inputs. Current raw evidence is under `docs/evidence/v1.0.0/`. Older files directly in `docs/evidence/` record historical development checks, including original-client failures, and are not represented as current release results.

## Executed checks

| Check | Result and scope |
|---|---|
| Go tests, race detector, vet, module verification | Passed on Linux, including recovery, nonblocking status, concurrent authentication, limits, quotas, append, directory paging, stall handling, log rotation and protocol tests. Commands/results: `go-checks.json`. |
| .NET locked restore, Release build and contracts | Passed; 6 contract tests, none skipped, zero build warnings/errors. |
| Windows x64 engine and self-contained GUI | Built successfully. Compilation is not native execution. |
| FTP IPv4/IPv6 | PASV/PORT, EPSV/EPRT, listing, rename, size and delete round trips passed. |
| Explicit/implicit FTPS | TLS 1.2/1.3, protected empty listings and verified certificates passed. PROT C, CCC and unbound data TLS were rejected. |
| Large transfers | 5,368,709,120 bytes (5 GiB) uploaded/downloaded over FTP, explicit FTPS, implicit FTPS and SFTP, with SHA-256 equality and offsets beyond 32 bits. |
| SFTP disconnect/resume | Connection deliberately dropped after 2,684,354,560 bytes; a new connection resumed and completed the verified 5-GiB file. APPEND-open and 64-bit reads passed. |
| Concurrent transfer load | Ten concurrent 1-GiB FTP downloads completed with matching SHA-256. One shared source file; this does not claim ten concurrent uploads. |
| Bandwidth | Four competing streams shared a 512-KiB/s global limit for 31 seconds within ±15%. Exact measured rate appears in `go-unit.txt`. Slow-user isolation and cancellation passed. |
| File failure behavior | Existing write locks, quota reservation and external growth checks passed; partial files retained, failed Close propagated. OS disk-full codes are mapped; a physically full Windows volume was not tested. |
| Protocol negatives/ASCII | Traversal/ADS/bounce rejection, REST/APPE/HASH and TYPE A CRLF round trip passed. |
| Recovery | Corrupt original retained; ordinary mutation blocked; validated restore disables autostart and leaves listeners stopped. Reader bounds/invalid fields rejected. |
| Resources/packages | Embedded English resource catalog, Windows PE metadata, package inventory, ZIP integrity and checksums inspected. No real UI interaction claimed. |

Large-transfer fixtures use fixed-size buffers and temporary synthetic identities/accounts. They do not load a 5-GiB file into memory and are excluded from executable packages. Concurrent authentication counts completed failures, so simultaneous successful logins do not trigger the five-failure ban; both behaviors have regression tests.

## Unexecuted target acceptance

| Area | Evidence status |
|---|---|
| Windows SCM, boot/logoff, virtual service account | Assumed per user instruction; not executed. |
| NTFS junction/reparse/hardlink replacement races and ACLs | Not executed; handle-relative NT implementation cross-built. Linux tests do not replace NTFS evidence. |
| DPAPI and foreign/remote SID named-pipe denial | Not executed on Windows. |
| Clean offline VM, installer/upgrade/rollback/uninstall/firewall/data deletion | Setup compiled and scripts inspected; native execution not performed. |
| Screenshots, DPI 100–200%, accessibility, UI p95 and working-set budgets | Not executed; no screenshots or measurements invented. |
| NAT/LAN and two-private-host 1-GiB FXP captures in both roles | Not executed; directional policy and common IO covered in code/tests. |
| Original JetFXP 1.0.3 FTPS on Windows | Assumed. Historical Linux adapter session-resumption failures remain visible; no current native interoperability proof claimed. |
| Actual disk-full/crash/power-loss durability | No Windows full-volume or power-loss injection; no stronger durability promise than flush/atomic commit. |

`WINDOWS_ACCEPTANCE.md` retains procedures for these checks. All product versions are 1.0.0. Source, portable ZIP, installer, SBOM and external SHA256SUMS identify the delivered bytes. Builds are unsigned.
