// Tests the unchanged JetFXP 1.0.3 adapters. Client source is supplied separately.
using System.Security.Cryptography;
using System.Text.Json.Nodes;
using JetFXP.Core;
using JetFXP.Protocols.Ftp;
using JetFXP.Protocols.Sftp;
var input = JsonNode.Parse(await Console.In.ReadToEndAsync())!;
string host = input["host"]!.GetValue<string>(), password = input["password"]!.GetValue<string>();
var failures = new List<string>();
byte[] bytes = new byte[1024 * 1024];
RandomNumberGenerator.Fill(bytes);
SiteProfile Site(ProtocolKind kind) => new() { Name = "Synthetic server acceptance", Host = host, Port = input[kind switch { ProtocolKind.Sftp => "sftpPort", ProtocolKind.ImplicitFtps => "implicitPort", _ => "ftpPort" }]!.GetValue<int>(), Username = "test", Protocol = kind, AllowPlainFtp = true, ConnectSeconds = 10, OperationSeconds = 10 };
foreach (var kind in Enum.GetValues<ProtocolKind>())
{
    using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(45));
    var ct = timeout.Token;
    try
    {
        await using IRemoteFileClient ep = kind == ProtocolKind.Sftp ? new SftpEndpoint() : new FtpEndpoint();
        string? fingerprint = kind == ProtocolKind.Ftp ? null : input[kind == ProtocolKind.Sftp ? "sshFingerprint" : "tlsFingerprint"]!.GetValue<string>();
        await ep.ConnectAsync(Site(kind), new Secret(password), fingerprint, ct);
        string part = "/client-" + kind + ".part", final = "/client-" + kind + ".bin";
        await using (var stream = await ep.OpenWriteAsync(part, 0, ct))
        {
            await stream.Stream.WriteAsync(bytes.AsMemory(0, bytes.Length / 2), ct);
            await stream.CompleteAsync(ct);
        }
        await using (var stream = await ep.OpenWriteAsync(part, bytes.Length / 2, ct))
        {
            await stream.Stream.WriteAsync(bytes.AsMemory(bytes.Length / 2), ct);
            await stream.CompleteAsync(ct);
        }
        await ep.RenameAsync(part, final, false, ct);
        await using (var stream = await ep.OpenReadAsync(final, 0, ct))
        {
            using var output = new MemoryStream();
            await stream.Stream.CopyToAsync(output, ct);
            await stream.CompleteAsync(ct);
            if (!bytes.AsSpan().SequenceEqual(output.ToArray()))
                throw new Exception(kind + " content mismatch");
        }
        if ((await ep.StatAsync(final, ct))?.Size != bytes.Length)
            throw new Exception(kind + " listing/stat mismatch");
        await using (var stream = await ep.OpenWriteAsync(part, 0, ct))
        {
            await stream.Stream.WriteAsync(bytes, ct);
            await stream.CompleteAsync(ct);
        }
        await ep.RenameAsync(part, final, true, ct);
        await ep.SetModifiedAsync(final, DateTimeOffset.UtcNow.AddDays(-1), ct);
        if (kind != ProtocolKind.Sftp)
        {
            string? hash = await ep.Sha256Async(final, ct);
            if (!string.Equals(hash, Convert.ToHexString(SHA256.HashData(bytes)), StringComparison.OrdinalIgnoreCase))
                throw new Exception(kind + " SHA256 mismatch: reported=" + (hash ?? "null") + " expected=" + Convert.ToHexString(SHA256.HashData(bytes)));
        }
        await ep.RemoveAsync(final, EntryKind.File, ct);
        Console.WriteLine($"PASS unchanged JetFXP adapter: {kind}; staging, resume, read, rename, overwrite, timestamp");
    }
    catch (Exception ex) { failures.Add(kind.ToString()); Console.WriteLine($"FAIL unchanged JetFXP adapter: {kind}: {ex.Message}"); }
}
// Exercises the exact Direct-FXP client code with two control sessions. It is a local
// command-sequence test, not the required two-private-host foreign-peer acceptance.
try
{
    using var timeout = new CancellationTokenSource(TimeSpan.FromSeconds(45));
    var ct = timeout.Token;
    await using (var source = new FtpEndpoint())
    await using (var target = new FtpEndpoint())
    {
        await source.ConnectAsync(Site(ProtocolKind.Ftp), new Secret(password), null, ct);
        await target.ConnectAsync(Site(ProtocolKind.Ftp), new Secret(password), null, ct);
        const string from = "/fxp-source", to = "/fxp-target.part";
        await using (var f = await source.OpenWriteAsync(from, 0, ct))
        {
            await f.Stream.WriteAsync(bytes, ct);
            await f.CompleteAsync(ct);
        }
        await new FxpTransferService().TransferDirectAsync(source, from, target, to, ct);
        if (await target.Sha256Async(to, ct) != await source.Sha256Async(from, ct))
            throw new Exception("Direct FXP hash mismatch");
        await source.RemoveAsync(from, EntryKind.File, ct);
        await target.RemoveAsync(to, EntryKind.File, ct);
        Console.WriteLine("PASS exact JetFXP Direct-FXP command sequence (two loopback control sessions)");
    }

}
catch (Exception ex) { failures.Add("FXP command sequence"); Console.WriteLine("FAIL FXP command sequence: " + ex.Message); }
Environment.ExitCode = failures.Count == 0 ? 0 : 1;
