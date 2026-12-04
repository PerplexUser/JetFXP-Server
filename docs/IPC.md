# Local IPC v1

Transport: `\\.\pipe\JetFXP-Server.<instanceId>.v1` on Windows, local ACL and token verified. No administrative network port. Metadata in protected `Data/connection.json` contains instance ID/PID; the GUI independently checks the actual pipe server process path. One request per connection, maximum eight concurrent clients, 90-second server deadline.

Frame: unsigned 32-bit little-endian byte length, followed by UTF-8 JSON; 1–1,048,576 bytes. Requests have `version:1`, nonempty `id` (≤128 characters), `method`, `payload`. Responses echo version and ID and contain either `result` or `error:{code,message}`. Unknown methods/fields, trailing JSON and oversized frames are rejected. The C# and Go tests consume the same request/config fixtures under `schemas/fixtures`.

| Method | Payload / result |
|---|---|
| Handshake, GetStatus, GetConfig, ListSessions | Empty object. Status/config are snapshots; password hashes become `<unchanged>`. |
| ValidateConfig, ApplyConfig | `{config,expectedRevision,restart,passwords:{userId:newPassword}}`. Full validation; apply uses optimistic revision and single-writer commit. |
| Start, Stop, Restart | Empty object. State transitions run in the engine. |
| DisconnectSession, AbortTransfer | `{sessionId}`. Missing sessions fail explicitly. |
| Poll | `{after:sequence}`. At most 500 events returned from a 5,000-event ring plus logging warning. Gaps indicate bounded history, not durable subscription. |
| ResetPassword | `{userId,password,expectedRevision}`. Hash is generated inside engine; user's active sessions close. |
| GenerateIdentity | `{kind:"TLS" or "SSH",names:[SANs]}`. Returns ID, public material, fingerprint/validity. Does not activate it automatically. |
| ImportIdentity | `{kind,private,certificate}`. Explicit local import, then DPAPI storage. Private material never returned. |
| GetIdentity | `{id}`. Public identity information only. |
| EffectiveRights | `{userId,path}`. Allow/deny and rule origin per right; operations additionally enforce ancestor/combined rights. |
| Backup | Empty object. Base64 DPAPI-protected configuration, excludes key files and shares. |
| Restore | `{data:base64,expectedRevision}`. Requires stopped server; validates before commit. |

JSON schemas describe structural data. The authoritative engine validation additionally checks CIDRs, port overlap, mount and key validity, quotas, credentials, ACL semantics and filesystem accessibility. Payload-specific validation lives in `engine/internal/ipc`; there is no generic file/process execution command.

The engine CLI `--command` accepts one **unframed** equivalent request from stdin while exclusively owning the stopped Data directory. It exists for local administration/testing; it is not a listening endpoint. Avoid embedding secrets in command-line arguments or shell history.

Version 1.0.0 administration additions (wire protocol remains v1):

| Method | Behavior |
|---|---|
| ValidateConfig | Returns `{valid:true,requiresRestart:bool}` after full validation; account/group/logging/startup changes do not restart listeners. |
| TestBindings | `{config}`; requires Stopped/Error, opens each enabled binding and releases all sockets on success/failure. Does not accept protocol sessions. |
| GetRecovery | Reports recovery reason, backup availability/error and redacted candidate; no passwords/private keys. |
| RecoverBackup | Validates and restores the preserved previous snapshot; retains the corrupt file, disables autostart, remains stopped. |
| Restore | Existing protected backup restore also works in recovery mode. |
| Shutdown | Stops listeners and exits the process after the successful response is written. Used for deliberate portable exit and uninstall. |

Configuration v1 adds optional group `disabled` (default false) and `logging:{maxMiB,archives,debug}` (defaults 10/5/false), preserving old snapshots. Strict validation rejects out-of-range values and unknown fields. During recovery only Handshake/GetStatus/Poll/ListSessions/GetRecovery/RecoverBackup/Restore/Shutdown are available.
