using System.Diagnostics;
using System.IO.Pipes;
using System.Runtime.InteropServices;
using System.Security.Principal;
using System.Text;
using System.Text.Json.Nodes;
using JetFXP.Server.Contracts;
namespace JetFXP.Server.Desktop;

internal sealed class EngineClient
{
    [DllImport("kernel32.dll", SetLastError = true)] static extern bool GetNamedPipeServerProcessId(Microsoft.Win32.SafeHandles.SafePipeHandle pipe, out uint pid);
    [DllImport("kernel32.dll", SetLastError = true)] static extern nint OpenProcess(uint access, bool inherit, uint pid);
    [DllImport("kernel32.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern bool QueryFullProcessImageName(nint process, uint flags, StringBuilder name, ref uint length);
    [DllImport("kernel32.dll")] static extern bool CloseHandle(nint handle);
    public async Task EnsureAsync(bool startService = false)
    {
        if (Program.Service)
        {
            if (!startService)
                return;
            try
            {
                await CallAsync("Handshake");
                return;
            }
            catch (Exception ex) when (ex is IOException or TimeoutException or OperationCanceledException) { }
            ;
            var start = new ProcessStartInfo("sc.exe") { UseShellExecute = true, Verb = "runas" };
            start.ArgumentList.Add("start");
            start.ArgumentList.Add("JetFXP-Server");
            using var process = Process.Start(start);
            if (process != null)
                await process.WaitForExitAsync();
            for (int i = 0; i < 30; i++)
            {
                await Task.Delay(200);
                try
                {
                    await CallAsync("Handshake");
                    return;
                }
                catch (Exception ex) when (ex is IOException or TimeoutException or OperationCanceledException) { }
            }
            throw new IOException(Strings.Get("SD5441491AC0A"));
        }
        try
        {
            await CallAsync("Handshake");
            return;
        }
        catch (Exception ex) when (ex is IOException or TimeoutException or OperationCanceledException or InvalidOperationException) { }
        ;
        if (!File.Exists(Program.Engine))
            throw new IOException(Strings.Get("SFE6ABA52B879"));
        Directory.CreateDirectory(Program.Data);
        var p = new ProcessStartInfo(Program.Engine) { UseShellExecute = false, CreateNoWindow = true, WorkingDirectory = AppContext.BaseDirectory };
        p.ArgumentList.Add("--data");
        p.ArgumentList.Add(Program.Data);
        p.ArgumentList.Add("--background");
        Process.Start(p);
        for (int i = 0; i < 30; i++)
        {
            await Task.Delay(150);
            try
            {
                await CallAsync("Handshake");
                return;
            }
            catch (Exception ex) when (ex is IOException or TimeoutException or OperationCanceledException) { }
        }
        throw new IOException(Strings.Get("SE990DFED7B96"));
    }
    public async Task<JsonNode?> CallAsync(string method, object? payload = null)
    {
        using var cts = new CancellationTokenSource(TimeSpan.FromSeconds(method is "Stop" or "Restart" or "ApplyConfig" or "Shutdown" ? 85 : 15));
        string metadata = Path.Combine(Program.Data, "connection.json");
        if (!File.Exists(metadata))
            throw new IOException(Program.Portable ? "The engine is not connected." : "The Windows service is not connected. Start the JetFXP-Server service or install the portable package.");
        var info = JsonNode.Parse(await File.ReadAllTextAsync(metadata, cts.Token))!;
        string id = info.Text("instanceId");
        if (!Guid.TryParseExact(id, "D", out _))
            throw new IOException(Strings.Get("SDCF38DB3F64D"));
        using var pipe = new NamedPipeClientStream(".", "JetFXP-Server." + id + ".v1", PipeDirection.InOut, PipeOptions.Asynchronous, TokenImpersonationLevel.Identification);
        await pipe.ConnectAsync(1500, cts.Token);
        VerifyServer(pipe);
        string rid = Guid.NewGuid().ToString();
        await Protocol.WriteAsync(pipe, new
        {
            version = 1,
            id = rid,
            method,
            payload = payload ?? new
            {
            }
        }, cts.Token);
        var response = await Protocol.ReadAsync(pipe, cts.Token);
        if (response.Number("version") != 1 || response.Text("id") != rid)
            throw new IOException(Strings.Get("S21ABD176EC4E"));
        if (response["error"] is JsonNode error)
            throw new InvalidOperationException(error.Text("message"));
        return response["result"]?.DeepClone();
    }
    static void VerifyServer(NamedPipeClientStream pipe)
    {
        if (!GetNamedPipeServerProcessId(pipe.SafePipeHandle, out uint pid))
            throw new IOException(Strings.Get("S599C8AF09345"));
        nint process = OpenProcess(0x1000, false, pid);
        if (process == 0)
            throw new IOException(Strings.Get("S563DA8C4E4DF"));
        try
        {
            var path = new StringBuilder(32768);
            uint length = 32768;
            if (!QueryFullProcessImageName(process, 0, path, ref length) || !string.Equals(Path.GetFullPath(path.ToString()), Path.GetFullPath(Program.Engine), StringComparison.OrdinalIgnoreCase))
                throw new IOException(Strings.Get("S7430D8A22735"));
        }
        finally { CloseHandle(process); }
    }
}
