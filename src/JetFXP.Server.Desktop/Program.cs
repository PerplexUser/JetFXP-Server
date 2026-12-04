using System.Diagnostics;
using System.Text.Json.Nodes;
namespace JetFXP.Server.Desktop;

internal static class Program
{
    [STAThread]
    static void Main()
    {
        Application.SetHighDpiMode(HighDpiMode.PerMonitorV2);
        Application.EnableVisualStyles();
        Application.SetCompatibleTextRenderingDefault(false);
        Application.SetDefaultFont(SystemFonts.MessageBoxFont!);
        Application.ThreadException += (_, e) => MessageBox.Show(e.Exception.Message, Strings.Get("S627BF23CADC9"), MessageBoxButtons.OK, MessageBoxIcon.Error);
        Application.Run(new MainForm());
    }
    internal static bool Service => File.Exists(Path.Combine(AppContext.BaseDirectory, "JetFXP-Server.service"));
    internal static bool Portable => File.Exists(Path.Combine(AppContext.BaseDirectory, "JetFXP-Server.portable"));
    internal static string Data => Portable ? Path.Combine(AppContext.BaseDirectory, "Data") : Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.CommonApplicationData), "JetFXP-Server");
    internal static string Engine => Path.Combine(AppContext.BaseDirectory, "JetFXP-Server.Engine.exe");
    internal static void OpenWebsite() => Process.Start(new ProcessStartInfo("https://www.perplex.click") { UseShellExecute = true });
    internal static void OpenDocument(string file)
    {
        string p = Path.Combine(AppContext.BaseDirectory, file);
        if (File.Exists(p))
            Process.Start(new ProcessStartInfo(p) { UseShellExecute = true });
        else
            MessageBox.Show(Strings.Format("S76CE8414702F", file), Strings.Get("S627BF23CADC9"));
    }
}
