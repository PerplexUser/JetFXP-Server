# JetFXP-Server · 1.0.0

Standalone Windows 11 x64 server with native WinForms administration and a separate Go engine. Includes FTP, explicit/implicit FTPS, SFTP, and optional Direct FXP with a shared permissions and filesystem layer. The JetFXP client has not been modified and is not included.

## Getting started

1. Extract the entire portable ZIP into a writable local NTFS folder; keep both EXEs and `JetFXP-Server.portable` together.
2. Run `JetFXP-Server.exe` as a regular user. The setup wizard starts with listeners stopped and bound to loopback addresses.
3. Select a separate, existing shared folder, configure the account and protocols, verify fingerprints independently, and explicitly start the server.
4. For operation as a service, use the installer and grant `NT SERVICE\JetFXP-Server` the required NTFS permissions only on the shared folder. The .NET runtime is included.

The English-language interface provides account/group management, inherited directory permissions, a setup wizard, settings, activity/logs, a system tray icon, a listener binding test, and recovery of corrupted configurations. Firewall rules, automatic startup, and Direct FXP must be explicitly enabled. No online account, no telemetry, no database.

## Verification status

At the user's explicit request, this release is labeled **1.0.0 without a dev suffix**. In accordance with the user's decision, Windows 11 compatibility is treated as an assumption for the target platform; native Windows tests are not reported as having been performed. The test report distinguishes completed builds and protocol tests from outstanding Windows and two-computer acceptance tests. The earlier Linux test of the unmodified client FTPS adapters failed because of TLS session resumption; independent FTPS tests pass. The security check remains enabled.

The applications and installer are **unsigned**; Windows may display a SmartScreen warning. Checksums are provided in `SHA256SUMS.txt`. `GETTING_STARTED.md`, `BACKUP_RESTORE.md`, `KNOWN_LIMITATIONS.md`, and `RELEASE_TEST_REPORT.md` are included in the binary package or under `docs/` in the source tree.

## Building from source

Pinned requirements: .NET SDK **10.0.404**, Go **1.27.4**, Python **3.12**, NSIS **3.13** with amd64 Unicode support. On Windows:

```powershell
./scripts/build.ps1 -MakeNsis 'C:\Program Files (x86)\NSIS\makensis.exe'
./scripts/smoke-test.ps1 -PackageDirectory '.\artifacts\portable'
```

The source archive includes build scripts, lockfiles, tests, resources, requirements documents, a traceability matrix, an SBOM, and license notices. An external directory containing the client source is required only for the optional compatibility test. Build details: `docs/BUILDING.md`. Byte-identical rebuilds have not been verified.

Michael Lappenbusch · [© by www.perplex.click](https://www.perplex.click) · Original code is licensed under the MIT license. Third-party code retains its own licenses; see `THIRD_PARTY_NOTICES.txt`.
