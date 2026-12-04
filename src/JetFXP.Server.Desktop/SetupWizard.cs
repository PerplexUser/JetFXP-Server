using System.Text.Json.Nodes;
using JetFXP.Server.Contracts;
namespace JetFXP.Server.Desktop;

internal sealed class SetupWizard : Form
{
    readonly EngineClient engine; readonly JsonObject config; readonly Panel host; readonly Label heading; readonly Button next, back; readonly FlowLayoutPanel[] pages;
    readonly ComboBox mode, bind; readonly TextBox root, login, password, custom, sans; readonly CheckBox write, sftp, explicitTls, implicitTls, plain, start;
    readonly NumericUpDown ftpPort, sftpPort, implicitPort; readonly Label summary; int step;
    public SetupWizard(JsonObject c, EngineClient client)
    {
        config = (JsonObject)c.DeepClone();
        engine = client;
        Text = Strings.Get("S8B59798BC9AE");
        Size = new Size(800, 690);
        MinimumSize = new Size(720, 620);
        StartPosition = FormStartPosition.CenterParent;
        Icon = Artwork.WindowIcon();
        heading = Ui.Label("");
        heading.Dock = DockStyle.Top;
        heading.Height = 56;
        heading.Font = new Font(Font.FontFamily, 16, FontStyle.Bold);
        heading.Padding = new Padding(18, 8, 0, 0);
        host = new Panel { Dock = DockStyle.Fill };
        pages = Enumerable.Range(0, 5).Select(_ => Ui.Stack()).ToArray();
        mode = Ui.Choice(["Private", "Public", "Mixed"], "Private");
        Ui.Field(pages[0], Strings.Get("S741EA8F49B3F"), mode);
        pages[0].Controls.Add(Ui.Label(Strings.Get("S09886025E8FD")));
        root = Ui.Text();
        Ui.Field(pages[1], Strings.Get("S1F778130CB1F"), Ui.FolderField(root));
        login = Ui.Text();
        password = Ui.Text();
        password.UseSystemPasswordChar = true;
        write = Ui.Check(Strings.Get("SD3242CAD9747"), true);
        Ui.Field(pages[1], Strings.Get("S57C6DE60751C"), login);
        Ui.Field(pages[1], Strings.Get("S649835645CAF"), password);
        pages[1].Controls.Add(write);
        pages[1].Controls.Add(Ui.Label(Strings.Get("S9DCF77F2DA0E")));
        sftp = Ui.Check(Strings.Get("S9F0F0ED8CECE"), true);
        explicitTls = Ui.Check(Strings.Get("SED18A4042D68"), false);
        implicitTls = Ui.Check(Strings.Get("S40F97E7F9D12"), false);
        plain = Ui.Check(Strings.Get("S4C299360549D"), false);
        sftpPort = Ui.Number(22, 1, 65535);
        ftpPort = Ui.Number(21, 1, 65535);
        implicitPort = Ui.Number(990, 1, 65535);
        pages[2].Controls.Add(Ui.Row(sftp, sftpPort));
        pages[2].Controls.Add(Ui.Row(explicitTls, ftpPort));
        pages[2].Controls.Add(Ui.Row(implicitTls, implicitPort));
        pages[2].Controls.Add(plain);
        sans = Ui.Text("localhost, 127.0.0.1, ::1");
        Ui.Field(pages[2], Strings.Get("S36440F6EBE82"), sans);
        pages[2].Controls.Add(Ui.Label(Strings.Get("S93827FF22993")));
        bind = Ui.Choice(["Loopback only", "All IPv4 and IPv6 interfaces", "Custom addresses"], "Loopback only");
        custom = Ui.Text("127.0.0.1, ::1");
        Ui.Field(pages[3], Strings.Get("S456C76E629EC"), bind);
        Ui.Field(pages[3], Strings.Get("S6180306742C5"), custom);
        pages[3].Controls.Add(Ui.Label(Strings.Get("SB69637957E40")));
        summary = Ui.Label("");
        start = Ui.Check(Strings.Get("S8F2C84D2BA75"), false);
        pages[4].Controls.Add(summary);
        pages[4].Controls.Add(start);
        pages[4].Controls.Add(Ui.Label(Strings.Get("S61B68D2F659A")));
        var footer = new FlowLayoutPanel { Dock = DockStyle.Bottom, Height = 52, FlowDirection = FlowDirection.RightToLeft, BackColor = Artwork.Bar };
        next = Ui.Button(Strings.Get("S1FF57A29D7C9"), () => _ = NextAsync());
        back = Ui.Button(Strings.Get("S76900F1BFD16"), () => { step--; ShowPage(); });
        var cancel = Ui.Button(Strings.Get("S19766ED6CCB2"));
        cancel.DialogResult = DialogResult.Cancel;
        footer.Controls.AddRange([cancel, next, back]);
        Controls.Add(host);
        Controls.Add(heading);
        Controls.Add(footer);
        CancelButton = cancel;
        AcceptButton = next;
        ShowPage();
    }
    void ShowPage()
    {
        host.Controls.Clear();
        host.Controls.Add(pages[step]);
        heading.Text = $"Setup {step + 1} of 5 · " + new[] { "Access mode", "Share and account", "Protocols and identity", "Network", "Review and save" }[step];
        back.Enabled = step > 0;
        next.Text = step == 4 ? "Save setup" : "Next";
        if (step == 4)
            summary.Text = Strings.Format("S5A7E1CB9DEDA", mode.Text, root.Text, (mode.Text == "Public" ? "Guest (read-only)" : login.Text), string.Join(", ", new[] { sftp.Checked ? "SFTP" : "", explicitTls.Checked ? "Explicit FTPS" : "", implicitTls.Checked ? "Implicit FTPS" : "", plain.Checked ? "Plain FTP" : "" }.Where(x => x != "")), string.Join(", ", Bindings()), (config.Flag("autoStart") ? "enabled by installer" : "disabled"));
    }
    string[] Bindings() => bind.SelectedIndex switch { 0 => ["127.0.0.1", "::1"], 1 => ["0.0.0.0", "::"], _ => custom.Text.Split(',', StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries) };
    async Task NextAsync()
    {
        try
        {
            if (step == 1)
            {
                if (!Directory.Exists(root.Text))
                    throw new InvalidOperationException(Strings.Get("SB163A511711A"));
                if (mode.Text != "Public" && (string.IsNullOrWhiteSpace(login.Text) || password.Text.EnumerateRunes().Count() < 12))
                    throw new InvalidOperationException(Strings.Get("S87BD2EA6DA27"));
            }
            if (step == 2)
            {
                if (!sftp.Checked && !explicitTls.Checked && !implicitTls.Checked && !plain.Checked)
                    throw new InvalidOperationException(Strings.Get("S6860B86624FD"));
                if (mode.Text != "Private" && !explicitTls.Checked && !implicitTls.Checked && !plain.Checked)
                    throw new InvalidOperationException(Strings.Get("SDBD4697943BA"));
                if (plain.Checked && !Ui.Confirm(this, Strings.Get("S4FEC9E011C35")))
                    return;
            }
            if (step < 4)
            {
                step++;
                ShowPage();
                return;
            }
            next.Enabled = false;
            back.Enabled = false;
            var protocols = new List<string>();
            if (sftp.Checked)
                protocols.Add("Sftp");
            if (explicitTls.Checked || implicitTls.Checked)
                protocols.Add("Ftps");
            if (plain.Checked)
                protocols.Add("Ftp");
            config["mode"] = mode.Text;
            config["setupCompleted"] = true;
            var users = new JsonArray();
            var passwords = new Dictionary<string, string>();
            if (mode.Text != "Public")
            {
                var u = Model.Account();
                u["login"] = login.Text.Trim();
                u["displayName"] = login.Text.Trim();
                u["mounts"] = new JsonArray(new JsonObject { ["virtualPath"] = "/", ["physicalRoot"] = Path.GetFullPath(root.Text) });
                u["rules"] = Model.Rules(write.Checked);
                u["protocols"] = Model.Strings(protocols);
                passwords[u.Text("id")] = password.Text;
                users.Add(u);
            }
            if (mode.Text != "Private")
            {
                var guest = Model.Account(true);
                guest["mounts"] = new JsonArray(new JsonObject { ["virtualPath"] = "/", ["physicalRoot"] = Path.GetFullPath(root.Text) });
                guest["protocols"] = Model.Strings(protocols.Where(p => p != "Sftp"));
                users.Add(guest);
            }
            config["users"] = users;
            var listeners = new JsonArray();
            void Add(string type, NumericUpDown port, string tls) => listeners.Add(new JsonObject { ["type"] = type, ["port"] = (int)port.Value, ["bind"] = Model.Strings(Bindings()), ["enabled"] = true, ["tlsMode"] = tls });
            if (sftp.Checked)
            {
                Add("Sftp", sftpPort, "Required");
                var key = await engine.CallAsync("GenerateIdentity", new
                {
                    kind = "SSH"
                });
                config["sshIdentity"] = key.Text("id");
            }
            if (explicitTls.Checked || plain.Checked)
                Add("Ftp", ftpPort, explicitTls.Checked ? (plain.Checked ? "Optional" : "Required") : "Off");
            if (implicitTls.Checked)
                Add("FtpsImplicit", implicitPort, "Required");
            if (explicitTls.Checked || implicitTls.Checked)
            {
                var cert = await engine.CallAsync("GenerateIdentity", new
                {
                    kind = "TLS",
                    names = sans.Text.Split(',', StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries)
                });
                config["tlsIdentity"] = cert.Text("id");
            }
            config["listeners"] = listeners;
            await engine.CallAsync("ApplyConfig", new
            {
                config,
                expectedRevision = config.Number("revision"),
                restart = false,
                passwords
            });
            if (start.Checked)
                await engine.CallAsync("Start");
            DialogResult = DialogResult.OK;
            Close();
        }
        catch (Exception ex) { Ui.Error(this, ex); next.Enabled = true; back.Enabled = step > 0; }
    }
}
