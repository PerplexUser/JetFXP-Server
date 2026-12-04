using System.Buffers.Binary;
using System.Text.Json;
using System.Text.Json.Nodes;
namespace JetFXP.Server.Contracts;

public static class Protocol
{
    public const int Version = 1, MaximumFrame = 1024 * 1024;
    public static readonly JsonSerializerOptions Json = new(JsonSerializerDefaults.Web) { WriteIndented = true };
    public static async Task WriteAsync(Stream stream, object value, CancellationToken ct)
    {
        byte[] data = JsonSerializer.SerializeToUtf8Bytes(value, Json);
        if (data.Length > MaximumFrame)
            throw new IOException("Request exceeds 1 MiB.");
        byte[] header = new byte[4];
        BinaryPrimitives.WriteInt32LittleEndian(header, data.Length);
        await stream.WriteAsync(header, ct);
        await stream.WriteAsync(data, ct);
        await stream.FlushAsync(ct);
    }
    public static async Task<JsonObject> ReadAsync(Stream stream, CancellationToken ct)
    {
        byte[] header = new byte[4];
        await stream.ReadExactlyAsync(header, ct);
        int length = BinaryPrimitives.ReadInt32LittleEndian(header);
        if (length < 1 || length > MaximumFrame)
            throw new IOException("Invalid engine response size.");
        byte[] data = new byte[length];
        await stream.ReadExactlyAsync(data, ct);
        return JsonNode.Parse(data)?.AsObject() ?? throw new IOException("Invalid engine response.");
    }
}
public static class Model
{
    public static readonly string[] Rights = ["list", "traverse", "read", "write", "overwrite", "append", "rename", "delete", "createDirectory", "removeDirectory", "setTimestamps"];
    public static JsonArray Strings(IEnumerable<string> values) => new(values.Where(v => v.Trim().Length > 0).Select(v => (JsonNode?)JsonValue.Create(v.Trim())).ToArray());
    public static string Text(this JsonNode? n, string key, string fallback = "") => n?[key]?.GetValue<string>() ?? fallback;
    public static bool Flag(this JsonNode? n, string key, bool fallback = false) => n?[key]?.GetValue<bool>() ?? fallback;
    public static long Number(this JsonNode? n, string key, long fallback = 0) => n?[key]?.GetValue<long>() ?? fallback;
    public static JsonObject Account(bool guest = false) => new() { ["id"] = Guid.NewGuid().ToString(), ["login"] = guest ? "anonymous" : "", ["displayName"] = "", ["enabled"] = true, ["guest"] = guest, ["authMode"] = "Password", ["publicKeys"] = new JsonArray(), ["groupId"] = "", ["mounts"] = new JsonArray(), ["rules"] = Rules(false), ["protocols"] = Strings(guest ? ["Ftps"] : ["Sftp"]), ["fxp"] = false, ["maxSessions"] = 0, ["rateKiB"] = 0, ["quotaMiB"] = 0, ["ipAccess"] = new JsonObject { ["allow"] = new JsonArray(), ["deny"] = new JsonArray() } };
    public static JsonArray Rules(bool write)
    {
        var rights = new JsonObject();
        foreach (string r in Rights)
            rights[r] = write || r is "list" or "traverse" or "read" ? "Allow" : "Inherit";
        return new JsonArray(new JsonObject { ["path"] = "/", ["inherit"] = true, ["rights"] = rights });
    }
}
