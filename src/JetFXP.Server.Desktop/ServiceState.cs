using System.Runtime.InteropServices;
namespace JetFXP.Server.Desktop;

internal static class ServiceState
{
    [DllImport("advapi32.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern nint OpenSCManager(string? machine, string? database, uint access);
    [DllImport("advapi32.dll", CharSet = CharSet.Unicode, SetLastError = true)] static extern nint OpenService(nint manager, string name, uint access);
    [DllImport("advapi32.dll", SetLastError = true)] static extern bool QueryServiceStatus(nint service, out Status status);
    [DllImport("advapi32.dll")] static extern bool CloseServiceHandle(nint handle);
    [StructLayout(LayoutKind.Sequential)] struct Status { public uint Type, State, Controls, Exit, SpecificExit, Checkpoint, WaitHint; }
    public static string Read()
    {
        nint manager = OpenSCManager(null, null, 1);
        if (manager == 0) return "Status unavailable";
        try {
            nint service = OpenService(manager, "JetFXP-Server", 4);
            if (service == 0) return Marshal.GetLastWin32Error() == 1060 ? "Not installed" : "Status unavailable";
            try {
                if (!QueryServiceStatus(service, out var status)) return "Status unavailable";
                return status.State switch { 1 => "Stopped", 2 => "Starting", 3 => "Stopping", 4 => "Running", 5 => "Resuming", 6 => "Pausing", 7 => "Paused", _ => "Unknown" };
            } finally { CloseServiceHandle(service); }
        } finally { CloseServiceHandle(manager); }
    }
}
