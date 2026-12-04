using System.Text.Json.Nodes;
using JetFXP.Server.Contracts;
namespace JetFXP.Server.Desktop;

internal sealed class SettingsDialog : Form
{
    public JsonObject Result
    {
        get; private set;
    }
    readonly NumericUpDown logSize, logArchives; readonly CheckBox debugLog; readonly ComboBox mode; readonly DataGridView listeners, peers; readonly NumericUpDown first, last; readonly TextBox publicIp, lan, allow, deny; readonly CheckBox fxp, auto; readonly Dictionary<string, NumericUpDown> limits = []; readonly Dictionary<string, NumericUpDown> security = []; readonly EngineClient engine; readonly Label identityText; JsonObject draft;
    public SettingsDialog(JsonObject configuration, EngineClient client, string initial = "Listeners")
    {
        engine = client;
        draft = (JsonObject)configuration.DeepClone();
        Result = draft;
        Text = Strings.Get("S3E8FB11EFC9E");
        Size = new Size(1000, 740);
        MinimumSize = new Size(820, 620);
        StartPosition = FormStartPosition.CenterParent;
        Icon = Artwork.WindowIcon();
        var tabs = new TabControl { Dock = DockStyle.Fill };
        FlowLayoutPanel Tab(string title)
        {
            var p = new TabPage(title);
            var s = Ui.Stack();
            p.Controls.Add(s);
            tabs.TabPages.Add(p);
            return s;
        }
        var general = Tab(Strings.Get("SC910D474DCD7"));
        mode = Ui.Choice(["Private", "Public", "Mixed"], draft.Text("mode"));
        Ui.Field(general, Strings.Get("S61766D586F4D"), mode);
        general.Controls.Add(Ui.Label(Strings.Get("SBA042877A6A7")));
        var lp = new TabPage(Strings.Get("SA16C88BA4C0C"));
        var layout = new TableLayoutPanel { Dock = DockStyle.Fill, RowCount = 2, ColumnCount = 1, Padding = new Padding(12) };
        layout.RowStyles.Add(new RowStyle(SizeType.Percent, 65));
        layout.RowStyles.Add(new RowStyle(SizeType.Percent, 35));
        listeners = Ui.Editable(("type", "Protocol"), ("port", "TCP port"), ("bind", "Bind IPs (comma-separated)"), ("tlsMode", "TLS: Off / Optional / Required"));
        listeners.Columns.Add(new DataGridViewCheckBoxColumn { Name = "enabled", HeaderText = Strings.Get("S92C1CDFDF4CB") });
        listeners.Columns["type"]!.ReadOnly = true;
        foreach (var l in draft["listeners"]!.AsArray())
            listeners.Rows.Add(l.Text("type"), l.Number("port"), string.Join(", ", l!["bind"]!.AsArray().Select(x => x!.GetValue<string>())), l.Text("tlsMode"), l.Flag("enabled"));
        var network = Ui.Stack();
        network.Padding = new Padding(4);
        first = Ui.Number(draft["passiveRange"].Number("first"), 1024, 65535);
        last = Ui.Number(draft["passiveRange"].Number("last"), 1024, 65535);
        publicIp = Ui.Text(draft.Text("publicIPv4"));
        lan = Ui.Text(Ui.Lines(draft["lanCidrs"]));
        network.Controls.Add(Ui.Row(Ui.Label(Strings.Get("SCC23EBBA0793")), first, Ui.Label(Strings.Get("S663EA1BFFFE5")), last));
        network.Controls.Add(Ui.Row(Ui.Button(Strings.Get("SCBECA2301AFC"), () => _ = TestBindingsAsync()), Ui.Button(Strings.Get("SDA54EE654EAA"), () => AddListener("Ftp", 21, "Required")), Ui.Button(Strings.Get("SE3087D42AFBD"), () => AddListener("FtpsImplicit", 990, "Required")), Ui.Button(Strings.Get("S875DA80BCA3C"), () => AddListener("Sftp", 22, "Required"))));
        Ui.Field(network, Strings.Get("SBD5F8C8D84BB"), publicIp);
        Ui.Field(network, Strings.Get("S810C6EA983AC"), lan);
        layout.Controls.Add(listeners, 0, 0);
        layout.Controls.Add(network, 0, 1);
        lp.Controls.Add(layout);
        tabs.TabPages.Add(lp);
        var sec = Tab(Strings.Get("S8F6FB4EB7F42"));
        allow = Ui.Text(Ui.Lines(draft["security"]?["ipAccess"]?["allow"]), true);
        deny = Ui.Text(Ui.Lines(draft["security"]?["ipAccess"]?["deny"]), true);
        Ui.Field(sec, Strings.Get("SB643A7208E27"), allow);
        Ui.Field(sec, Strings.Get("S6597D0938A98"), deny);
        foreach (var field in new[] { ("loginAttempts", "Failed attempts", 100), ("windowSeconds", "Window seconds", 3600), ("banSeconds", "Ban seconds", 86400) })
        {
            var n = Ui.Number(draft["security"].Number(field.Item1), 1, field.Item3);
            security.Add(field.Item1, n);
            Ui.Field(sec, field.Item2, n);
        }
        var lim = Tab(Strings.Get("SDFFB64DC7001"));
        foreach (var field in new[] { ("maxSessions", "Total sessions", 1, 1000), ("perIp", "Sessions per IP", 1, 1000), ("perUser", "Sessions per user", 1, 1000), ("maxTransfers", "Simultaneous transfers", 1, 100), ("rateKiB", "Total bandwidth KiB/s · 0 = unlimited", 0, 1000000000), ("idleSeconds", "Idle timeout seconds", 30, 86400), ("transferSeconds", "No-progress timeout seconds", 10, 3600), ("stopSeconds", "Graceful stop seconds", 0, 60) })
        {
            var n = Ui.Number(draft["limits"].Number(field.Item1), field.Item3, field.Item4);
            limits.Add(field.Item1, n);
            Ui.Field(lim, field.Item2, n);
        }
        var fp = new TabPage(Strings.Get("S8D7EC227E683"));
        var fxPanel = new Panel { Dock = DockStyle.Fill, Padding = new Padding(12) };
        fxp = Ui.Check(Strings.Get("SAB5BB8AD9F8D"), draft["fxp"].Flag("enabled"));
        fxp.Dock = DockStyle.Top;
        peers = Ui.Editable(("cidr", "Partner IPv4/CIDR"), ("direction", "Active / Passive"), ("first", "First target port"), ("last", "Last target port"));
        foreach (var p in draft["fxp"]!["peers"]!.AsArray())
            peers.Rows.Add(p.Text("cidr"), p.Text("direction"), p!["ports"].Number("first"), p!["ports"].Number("last"));
        var fn = Ui.Label(Strings.Get("SE6262D74D460"));
        fn.Dock = DockStyle.Bottom;
        fn.Height = 70;
        fxPanel.Controls.Add(peers);
        fxPanel.Controls.Add(fxp);
        fxPanel.Controls.Add(fn);
        fp.Controls.Add(fxPanel);
        tabs.TabPages.Add(fp);
        var certs = Tab(Strings.Get("S8D4D8FEF65EA"));
        identityText = Ui.Label(Strings.Get("SCF998407890E"));
        certs.Controls.Add(identityText);
        certs.Controls.Add(Ui.Row(Ui.Button(Strings.Get("S1DB687D4CA70"), () => _ = IdentityAsync("TLS", false)), Ui.Button(Strings.Get("S632221B0BB9B"), () => _ = IdentityAsync("TLS", true)), Ui.Button(Strings.Get("SB221C2BAB3A2"), () => _ = IdentityAsync("SSH", false)), Ui.Button(Strings.Get("SE7493E0B1C2B"), () => _ = IdentityAsync("SSH", true))));
        certs.Controls.Add(Ui.Label(Strings.Get("S8416A1ADEEBA")));
        var logging = Tab(Strings.Get("SD3EF01B4A9C9"));
        logSize = Ui.Number(Math.Max(1, draft["logging"].Number("maxMiB", 10)), 1, 1024);
        logArchives = Ui.Number(Math.Max(1, draft["logging"].Number("archives", 5)), 1, 50);
        debugLog = Ui.Check(Strings.Get("SEF1A419D7940"), draft["logging"].Flag("debug"));
        Ui.Field(logging, Strings.Get("S06CD619C2AA1"), logSize); Ui.Field(logging, Strings.Get("SF38C4AC1D9DC"), logArchives); logging.Controls.Add(debugLog);
        var startup = Tab(Strings.Get("S65D48235A91E"));
        auto = Ui.Check(!Program.Service ? "Start server on Windows sign-in" : "Start server automatically with Windows", draft.Flag("autoStart"));
        startup.Controls.Add(auto);
        startup.Controls.Add(Ui.Label(!Program.Service ? "Portable mode runs under your Windows account and ends at sign-out. Moving the folder requires re-registering sign-in startup." : "Installed mode uses the Windows service. Changing its startup type asks Windows for administrator authorization."));
        startup.Controls.Add(Ui.Label(Strings.Get("S9BCEC6931AD8")));
        var help = Tab(Strings.Get("S8087E71EB544"));
        help.Controls.Add(Ui.Label(Strings.Get("S33B8F277B7F1")));
        var footer = new FlowLayoutPanel { Dock = DockStyle.Bottom, Height = 50, FlowDirection = FlowDirection.RightToLeft, BackColor = Artwork.Bar };
        var cancel = Ui.Button(Strings.Get("S19766ED6CCB2"));
        cancel.DialogResult = DialogResult.Cancel;
        var save = Ui.Button(Strings.Get("S1509F561F241"), Save);
        footer.Controls.AddRange([cancel, save]);
        Controls.Add(tabs);
        Controls.Add(footer);
        AcceptButton = save;
        CancelButton = cancel;
        foreach (TabPage p in tabs.TabPages)
        if (p.Text == initial)
            tabs.SelectedTab = p;
        Shown += async (_, _) => await LoadIdentitiesAsync();
    }
    void AddListener(string type, int port, string tls) => listeners.Rows.Add(type, port, "127.0.0.1, ::1", tls, true);
    async Task TestBindingsAsync()
    {
        try {
            listeners.EndEdit(); var c = (JsonObject)draft.DeepClone(); var rows = new JsonArray();
            foreach (DataGridViewRow r in listeners.Rows) {
                if (r.IsNewRow) continue;
                rows.Add(new JsonObject { ["type"] = Ui.Cell(r, "type"), ["port"] = int.Parse(Ui.Cell(r, "port")), ["bind"] = Model.Strings(Ui.Cell(r, "bind").Split(',')), ["tlsMode"] = Ui.Cell(r, "tlsMode"), ["enabled"] = r.Cells["enabled"].Value is true });
            }
            c["listeners"] = rows; c["passiveRange"] = new JsonObject { ["first"] = (int)first.Value, ["last"] = (int)last.Value };
            var result = await engine.CallAsync("TestBindings", new { config = c });
            MessageBox.Show(this, "All bindings available. Test sockets have been closed.\n\n" + string.Join("\n", result!.AsArray().Select(x => x!.GetValue<string>())), Strings.Get("S8506B9B377AD"));
        } catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task LoadIdentitiesAsync()
    {
        try
        {
            var lines = new List<string>();
            foreach (string field in new[] { "tlsIdentity", "sshIdentity" })
            {
                string id = draft.Text(field);
                if (id.Length == 0)
                {
                    lines.Add(field + ": not configured");
                    continue;
                }
                var info = await engine.CallAsync("GetIdentity", new
                {
                    id
                });
                lines.Add(info.Text("kind") + "\n" + info.Text("fingerprint") + "\n" + (info?["names"] is JsonArray names ? string.Join(", ", names.Select(n => n!.GetValue<string>())) : "") + "\n" + (info.Text("kind") == "TLS" ? "Expires: " + info.Text("expires") : info.Text("public")));
            }
            identityText.Text = string.Join("\n\n", lines);
        }
        catch (Exception ex) { identityText.Text = ex.Message; }
    }
    async Task IdentityAsync(string kind, bool import)
    {
        try
        {
            if (!Ui.Confirm(this, Strings.Format("S94A2F31026E0", kind)))
                return;
            JsonNode? info;
            if (import)
            {
                using var d = new OpenFileDialog { Title = "Select private key PEM/OpenSSH", Filter = Strings.Get("S00451B58E961") };
                if (d.ShowDialog(this) != DialogResult.OK)
                    return;
                string privateKey = await File.ReadAllTextAsync(d.FileName);
                string cert = "";
                if (kind == "TLS")
                {
                    d.Title = "Select certificate chain PEM";
                    if (d.ShowDialog(this) != DialogResult.OK)
                        return;
                    cert = await File.ReadAllTextAsync(d.FileName);
                }
                info = await engine.CallAsync("ImportIdentity", new
                {
                    kind,
                    @private = privateKey,
                    certificate = cert
                });
            }
            else
            {
                string[] names = [];
                if (kind == "TLS")
                {
                    string? input = Ui.Prompt(this, Strings.Get("SE69F8A87E27A"), Strings.Get("S4A1874518D99"));
                    if (input == null)
                        return;
                    names = input.Split(',', StringSplitOptions.TrimEntries | StringSplitOptions.RemoveEmptyEntries);
                }
                info = await engine.CallAsync("GenerateIdentity", new
                {
                    kind,
                    names
                });
            }
            draft[kind == "TLS" ? "tlsIdentity" : "sshIdentity"] = info.Text("id");
            await LoadIdentitiesAsync();
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    void Save()
    {
        try
        {
            listeners.EndEdit();
            peers.EndEdit();
            if (fxp.Checked && !Result["fxp"].Flag("enabled") && !Ui.Confirm(this, Strings.Get("S00BEA004764B")))
                return;
            draft["mode"] = mode.Text;
            var ls = new JsonArray();
            foreach (DataGridViewRow r in listeners.Rows)
            {
                if (r.IsNewRow)
                    continue;
                ls.Add(new JsonObject { ["type"] = Ui.Cell(r, "type"), ["port"] = int.Parse(Ui.Cell(r, "port")), ["bind"] = Model.Strings(Ui.Cell(r, "bind").Split(',')), ["tlsMode"] = Ui.Cell(r, "tlsMode"), ["enabled"] = r.Cells["enabled"].Value is true });
            }
            draft["listeners"] = ls;
            draft["passiveRange"] = new JsonObject { ["first"] = (int)first.Value, ["last"] = (int)last.Value };
            draft["publicIPv4"] = publicIp.Text.Trim();
            draft["lanCidrs"] = Ui.ReadLines(lan);
            foreach (var (key, n) in limits)
                draft["limits"]![key] = (long)n.Value;
            foreach (var (key, n) in security)
                draft["security"]![key] = (long)n.Value;
            draft["security"]!["ipAccess"] = new JsonObject { ["allow"] = Ui.ReadLines(allow), ["deny"] = Ui.ReadLines(deny) };
            var ps = new JsonArray();
            foreach (DataGridViewRow r in peers.Rows)
            {
                if (r.IsNewRow)
                    continue;
                ps.Add(new JsonObject { ["cidr"] = Ui.Cell(r, "cidr"), ["direction"] = Ui.Cell(r, "direction"), ["ports"] = new JsonObject { ["first"] = int.TryParse(Ui.Cell(r, "first"), out int a) ? a : 0, ["last"] = int.TryParse(Ui.Cell(r, "last"), out int b) ? b : 0 } });
            }
            draft["fxp"] = new JsonObject { ["enabled"] = fxp.Checked, ["peers"] = ps };
            draft["autoStart"] = auto.Checked;
            draft["logging"] = new JsonObject { ["maxMiB"] = (int)logSize.Value, ["archives"] = (int)logArchives.Value, ["debug"] = debugLog.Checked };
            Result = draft;
            DialogResult = DialogResult.OK;
            Close();
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
}
