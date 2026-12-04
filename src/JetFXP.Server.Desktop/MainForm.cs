using System.Diagnostics;
using System.Reflection;
using System.Text;
using System.Text.Json;
using System.Text.Json.Nodes;
using Microsoft.Win32;
using JetFXP.Server.Contracts;
namespace JetFXP.Server.Desktop;

internal sealed class MainForm : Form
{
    readonly EngineClient engine = new(); readonly TreeView tree = new(); readonly Panel content = new(); readonly Label overview = Ui.Label(Strings.Get("SD0EF4DBDF301")); readonly ToolStripStatusLabel state = new("Engine disconnected"), counts = new("0 sessions"); readonly DataGridView activity = Ui.Grid(("id", "Session"), ("user", "User"), ("protocol", "Protocol"), ("ip", "IP"), ("connected", "Connected"), ("path", "Virtual path"), ("direction", "Direction"), ("bytes", "Bytes"), ("rate", "KiB/s"), ("idle", "Idle seconds"), ("transferId", "Transfer ID"), ("fxpRole", "FXP role"), ("fxpPeer", "FXP peer")); readonly DataGridView logs = Ui.Grid(("time", "Time UTC"), ("level", "Level"), ("eventId", "Event"), ("user", "User"), ("protocol", "Protocol"), ("sessionId", "Session"), ("transferId", "Transfer"), ("message", "Message")); readonly ComboBox level = Ui.Choice(["All levels", "Debug", "Info", "Warning", "Error"], "All levels"); readonly TextBox search = Ui.Text(), logUser = Ui.Text(), logSession = Ui.Text(); readonly ComboBox logProtocol = Ui.Choice(["All protocols", "Ftp", "Ftps", "FtpsImplicit", "Sftp"], "All protocols"); readonly CheckBox pause = Ui.Check(Strings.Get("S1452EAE2E1AC"), false); readonly System.Windows.Forms.Timer timer = new() { Interval = 1000 }; readonly NotifyIcon tray; readonly List<JsonObject> events = []; readonly Dictionary<string, (long Bytes, DateTime Time)> samples = []; JsonObject? configuration; JsonNode? status; long sequence; bool refreshing, exiting, ready; DataGridView? entityGrid; string selected = "Overview";
    long lastUploaded, lastDownloaded; DateTime lastTotals = DateTime.UtcNow;
    public MainForm()
    {
        Text = Strings.Get("S627BF23CADC9");
        Icon = Artwork.WindowIcon();
        Size = new Size(1260, 850);
        MinimumSize = new Size(1024, 720);
        BackColor = Artwork.Panel;
        ForeColor = Artwork.Ink;
        KeyPreview = true;
        var menu = new MenuStrip();
        var server = new ToolStripMenuItem(Strings.Get("SC8ABFB4AC4FE"));
        Add(server, Strings.Get("S2077FF566DAF"), () => _ = ActionAsync("Start"));
        Add(server, Strings.Get("SADA2718612DD"), () => _ = ActionAsync("Stop"));
        Add(server, Strings.Get("S2D8F582A408B"), () => _ = ActionAsync("Restart"));
        Add(server, Strings.Get("S2EB7984C42B9"), Close);
        var configMenu = new ToolStripMenuItem(Strings.Get("S2103E283FA71"));
        Add(configMenu, Strings.Get("SD60183CFA04B"), () => _ = SettingsAsync());
        Add(configMenu, Strings.Get("SFB4E516A6554"), () => Select("Users"));
        Add(configMenu, Strings.Get("SDEB82EED524E"), () => Select("Groups"));
        Add(configMenu, Strings.Get("SCF017103FCAF"), () => _ = BackupAsync());
        Add(configMenu, Strings.Get("S12369384853A"), () => _ = RestoreAsync());
        var view = new ToolStripMenuItem(Strings.Get("SD8042EB735A9"));
        foreach (string name in new[] { "Overview", "Activity", "Logs" })
            Add(view, name, () => Select(name));
        var help = new ToolStripMenuItem(Strings.Get("S5A3CADEF7959"));
        Add(help, Strings.Get("S9C8072FD1876"), () => Program.OpenDocument("GETTING_STARTED.md"));
        Add(help, Strings.Get("S143A261F37A8"), () => _ = SetupAsync());
        Add(help, Strings.Get("S49EDB2D04031"), About);
        menu.Items.AddRange([server, configMenu, view, help]);
        MainMenuStrip = menu;
        var toolbar = new ToolStrip { GripStyle = ToolStripGripStyle.Hidden, Renderer = new ToolStripProfessionalRenderer(new Artwork.StripColors()), ImageScalingSize = new Size(20, 20) };
        ToolStripButton Tool(string text, string icon, Action action)
        {
            var b = new ToolStripButton(Strings.Text(text), Artwork.Symbol(icon)) { ToolTipText = text, DisplayStyle = ToolStripItemDisplayStyle.ImageAndText };
            b.Click += (_, _) => action();
            toolbar.Items.Add(b);
            return b;
        }
        Tool(Strings.Get("SE4BB9F1ECE9A"), "connect", () => _ = ActionAsync("Start"));
        Tool(Strings.Get("SCAE7D57BC067"), "disconnect", () => _ = ActionAsync("Stop"));
        Tool(Strings.Get("S6B983A81E5E8"), "refresh", () => _ = ActionAsync("Restart"));
        toolbar.Items.Add(new ToolStripSeparator());
        Tool(Strings.Get("S6B0CC904D081"), "sites", () => Select("Users"));
        Tool(Strings.Get("S74A883A037BC"), "queue", () => _ = SettingsAsync());
        Tool(Strings.Get("S0E9161011702"), "refresh", () => _ = RefreshAsync(true));
        var statusBar = new StatusStrip { BackColor = Artwork.Bar };
        var link = new ToolStripStatusLabel(Strings.Get("S0FA0689DF139")) { IsLink = true, Spring = true, TextAlign = ContentAlignment.MiddleRight };
        link.Click += (_, _) => Program.OpenWebsite();
        statusBar.Items.AddRange([state, new ToolStripStatusLabel(Strings.Get("SFFA9044B9340")), counts, link]);
        var vertical = new SplitContainer { Dock = DockStyle.Fill, Orientation = Orientation.Horizontal, SplitterWidth = 6, Size = new Size(1200, 720), SplitterDistance = 455, Panel1MinSize = 220, Panel2MinSize = 180 };
        var horizontal = new SplitContainer { Dock = DockStyle.Fill, SplitterWidth = 6, Size = new Size(1200, 450), SplitterDistance = 220, Panel1MinSize = 180, Panel2MinSize = 500 };
        tree.Dock = DockStyle.Fill;
        tree.HideSelection = false;
        tree.BorderStyle = BorderStyle.None;
        tree.BackColor = Artwork.Panel;
        tree.AccessibleName = Strings.Get("S2B98BCC66450");
        var root = tree.Nodes.Add("JetFXP-Server");
        foreach (string name in new[] { "Overview", "Listeners", "Users", "Groups", "Directory Access", "Security", "FXP", "Limits", "Startup", "Activity", "Logs" })
            root.Nodes.Add(new TreeNode(Strings.Text(name)) { Tag = name });
        root.Expand();
        tree.AfterSelect += (_, e) => { if (e.Node?.Parent != null) { selected = (string)e.Node.Tag!; _ = ShowPageAsync(); } };
        horizontal.Panel1.Controls.Add(tree);
        content.Dock = DockStyle.Fill;
        horizontal.Panel2.Controls.Add(content);
        vertical.Panel1.Controls.Add(horizontal);
        var tabs = new TabControl { Dock = DockStyle.Fill };
        var ap = new TabPage(Strings.Get("S38DA1505CA83"));
        var actions = new FlowLayoutPanel { Dock = DockStyle.Top, Height = 44, BackColor = Artwork.Bar };
        actions.Controls.AddRange([Ui.Button(Strings.Get("SF1142965D0E6"), () => _ = DisconnectAsync(false)), Ui.Button(Strings.Get("SEAC95B8AA987"), () => _ = DisconnectAsync(true))]);
        ap.Controls.Add(activity);
        ap.Controls.Add(actions);
        activity.Columns["id"]!.Width = 150;
        var lp = new TabPage(Strings.Get("SEA2100DC89AE"));
        var filters = new FlowLayoutPanel { Dock = DockStyle.Top, Height = 78, BackColor = Artwork.Bar };
        level.Width = 125;
        search.Width = 180;
        logUser.Width = 130; logUser.PlaceholderText = Strings.Get("S84703CFC1F76"); logUser.AccessibleName = Strings.Get("S76EAF71301C1");
        logSession.Width = 180; logSession.PlaceholderText = Strings.Get("SC8D967F96903"); logSession.AccessibleName = Strings.Get("SBD877F7E51A7");
        logProtocol.Width = 125; logProtocol.AccessibleName = Strings.Get("SAE984CA15729");
        search.PlaceholderText = Strings.Get("S1EC3E6718F70");
        filters.Controls.AddRange([level, logProtocol, logUser, logSession, search, pause, Ui.Button(Strings.Get("S4A4C59C5208E"), ExportLogs)]);
        lp.Controls.Add(logs);
        lp.Controls.Add(filters);
        tabs.TabPages.AddRange([ap, lp]);
        vertical.Panel2.Controls.Add(tabs);
        level.SelectedIndexChanged += (_, _) => RenderLogs();
        logProtocol.SelectedIndexChanged += (_, _) => RenderLogs();
        logUser.TextChanged += (_, _) => RenderLogs(); logSession.TextChanged += (_, _) => RenderLogs();
        search.TextChanged += (_, _) => RenderLogs();
        pause.CheckedChanged += (_, _) => { if (!pause.Checked) RenderLogs(); };
        Controls.Add(vertical);
        Controls.Add(toolbar);
        Controls.Add(menu);
        Controls.Add(statusBar);
        toolbar.Dock = DockStyle.Top;
        menu.Dock = DockStyle.Top;
        statusBar.Dock = DockStyle.Bottom;
        var trayMenu = new ContextMenuStrip();
        trayMenu.Items.Add(Strings.Get("SED077F3D8125"), null, (_, _) => { Show(); WindowState = FormWindowState.Normal; Activate(); });
        trayMenu.Items.Add(Strings.Get("SE4BB9F1ECE9A"), null, async (_, _) => await ActionAsync("Start"));
        trayMenu.Items.Add(Strings.Get("SCAE7D57BC067"), null, async (_, _) => await ActionAsync("Stop"));
        trayMenu.Items.Add(Strings.Get("SD17D84A60499"), null, (_, _) => Close());
        tray = new NotifyIcon { Icon = Icon, Text = Strings.Get("S5AA930B7D383"), ContextMenuStrip = trayMenu, Visible = true };
        tray.DoubleClick += (_, _) => { Show(); WindowState = FormWindowState.Normal; Activate(); };
        timer.Tick += async (_, _) => await RefreshAsync();
        Shown += async (_, _) => { try { await engine.EnsureAsync(); await RefreshAsync(true); ready = true; if (configuration is not null && !configuration.Flag("setupCompleted")) await SetupAsync(); } catch (Exception ex) { Ui.Error(this, ex); } finally { timer.Start(); Select("Overview"); } };
        FormClosing += ClosingAsync;
        Resize += (_, _) => { if (WindowState == FormWindowState.Minimized) Hide(); };
        KeyDown += (_, e) => { if (e.KeyCode == Keys.F5) { _ = RefreshAsync(true); e.Handled = true; } if (e.KeyCode == Keys.F6) { _ = SettingsAsync(); e.Handled = true; } };
    }
    static void Add(ToolStripMenuItem menu, string label, Action action)
    {
        var item = new ToolStripMenuItem(Strings.Text(label));
        item.Click += (_, _) => action();
        menu.DropDownItems.Add(item);
    }
    void Select(string name)
    {
        foreach (TreeNode n in tree.Nodes[0].Nodes)
        if ((string?)n.Tag == name)
        {
            tree.SelectedNode = n;
            return;
        }
    }
    async Task ActionAsync(string method)
    {
        try
        {
            if (method is "Stop" or "Restart" && !Ui.Confirm(this, Strings.Format("SE2E2E1BB354A", method)))
                return;
            if (method == "Start")
                await engine.EnsureAsync(true);
            await engine.CallAsync(method);
            await RefreshAsync(true);
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task RefreshAsync(bool config = false)
    {
        if (refreshing)
            return;
        refreshing = true;
        try
        {
            status = await engine.CallAsync("GetStatus");
            if (status.Text("state") == "RecoveryRequired") configuration = null;
            else if (config || configuration == null)
                configuration = (JsonObject)(await engine.CallAsync("GetConfig"))!;
            string value = status.Text("state");
            state.Text = value;
            state.ForeColor = value == "Running" ? Artwork.Success : value is "Error" or "RecoveryRequired" ? Artwork.Danger : Artwork.Ink;
            tray.Text = "JetFXP-Server · " + value;
            var sessions = status?["sessions"]?.AsArray() ?? new JsonArray();
            var totalsNow = DateTime.UtcNow;
            double interval = Math.Max(.001, (totalsNow - lastTotals).TotalSeconds);
            long uploaded = status.Number("uploaded"), downloaded = status.Number("downloaded");
            counts.Text = Strings.Format("AggregateRates", sessions.Count, Math.Max(0, uploaded - lastUploaded) / interval / 1024, Math.Max(0, downloaded - lastDownloaded) / interval / 1024);
            lastUploaded = uploaded; lastDownloaded = downloaded; lastTotals = totalsNow;
            overview.Text = Strings.Format("S23415A42199B", value.ToUpperInvariant(), status.Text("version"), (!Program.Service ? "Portable user process" : "Windows service: " + ServiceState.Read()), string.Join("\n", status?["listeners"]?.AsArray().Select(x => x!.GetValue<string>()) ?? []), sessions.Count, status.Number("uploaded"), status.Number("downloaded"), status.Text("error"), status.Text("logWarning"));
            if (!pause.Checked)
            {
                string? chosen = activity.CurrentRow?.Cells["id"].Value?.ToString();
                activity.Rows.Clear();
                var now = DateTime.UtcNow;
                foreach (var s in sessions)
                {
                    string id = s.Text("id");
                    long bytes = s.Number("bytes");
                    double rate = 0;
                    if (samples.TryGetValue(id, out var sample) && bytes >= sample.Bytes)
                        rate = (bytes - sample.Bytes) / Math.Max(.001, (now - sample.Time).TotalSeconds) / 1024;
                    samples[id] = (bytes, now);
                    int index = activity.Rows.Add(id, s.Text("user"), s.Text("protocol") + (s.Flag("tls") ? " · encrypted" : ""), s.Text("ip"), s.Text("connected"), s.Text("path"), s.Text("direction"), bytes.ToString("N0"), rate.ToString("N1"), DateTime.TryParse(s.Text("lastActivity"), out var last) ? Math.Max(0, (now - last.ToUniversalTime()).TotalSeconds).ToString("N0") : "", s.Text("transferId"), s.Text("fxpRole"), s.Text("fxpPeer"));
                    if (id == chosen)
                        activity.Rows[index].Selected = true;
                }
                foreach (string old in samples.Keys.Where(k => !sessions.Any(s => s.Text("id") == k)).ToArray())
                    samples.Remove(old);
            }
            var poll = await engine.CallAsync("Poll", new
            {
                after = sequence
            });
            foreach (var item in poll?["events"]?.AsArray() ?? new JsonArray())
            {
                var ev = (JsonObject)item!;
                events.Add((JsonObject)ev.DeepClone());
                sequence = Math.Max(sequence, ev.Number("sequence"));
            }
            if (events.Count > 5000)
                events.RemoveRange(0, events.Count - 5000);
            if (!pause.Checked)
                RenderLogs();
            if (config && ready)
                await ShowPageAsync();
        }
        catch (Exception ex) { state.Text = Strings.Get("S6EB56599CD86"); state.ForeColor = Artwork.Danger; overview.Text = "Engine unavailable\nWindows service: " + (Program.Service ? ServiceState.Read() : "Not installed (portable)") + "\n\n" + ex.Message + "\n\nUse Refresh to reconnect. No status is simulated."; }
        finally { refreshing = false; }
    }
    async Task ShowPageAsync()
    {
        content.Controls.Clear();
        entityGrid = null;
        var page = Ui.Stack();
        content.Controls.Add(page);
        var title = Ui.Label(selected);
        title.Font = new Font(Font.FontFamily, 16, FontStyle.Bold);
        page.Controls.Add(title);
        if (selected == "Overview")
        {
            page.Controls.Add(overview);
            if (status.Text("state") == "RecoveryRequired") {
                page.Controls.Add(Ui.Label(Strings.Get("S88DF4173153B")));
                page.Controls.Add(Ui.Row(Ui.Button(Strings.Get("SD76E89C9E02E"), () => _ = RecoverAsync()), Ui.Button(Strings.Get("S33C15B54838C"), () => _ = RestoreAsync())));
                return;
            }
            page.Controls.Add(Ui.Row(Ui.Button(Strings.Get("SE4BB9F1ECE9A"), () => _ = ActionAsync("Start")), Ui.Button(Strings.Get("SCAE7D57BC067"), () => _ = ActionAsync("Stop")), Ui.Button(Strings.Get("S143A261F37A8"), () => _ = SetupAsync())));
            return;
        }
        if (configuration == null)
        {
            page.Controls.Add(Ui.Label(Strings.Get("S7B86803A4A1C")));
            return;
        }
        if (selected is "Users" or "Groups")
        {
            content.Controls.Clear();
            entityGrid = selected == "Users" ? Ui.Grid(("id", "ID"), ("login", "Login"), ("display", "Display name"), ("enabled", "Enabled"), ("protocols", "Protocols")) : Ui.Grid(("id", "ID"), ("name", "Name"), ("enabled", "Enabled"), ("fxp", "FXP"));
            entityGrid.Columns["id"]!.Visible = false;
            var commands = new FlowLayoutPanel { Dock = DockStyle.Top, Height = 48, BackColor = Artwork.Bar };
            commands.Controls.AddRange([Ui.Button(Strings.Get("SAA2DCDF5626F"), () => _ = EditEntityAsync("Add")), Ui.Button(Strings.Get("S2B8A1A002B93"), () => _ = EditEntityAsync("Edit")), Ui.Button(Strings.Get("S7F743D4CC54A"), () => _ = EditEntityAsync("Copy")), Ui.Button(Strings.Get("SB7E3E4AA4257"), () => _ = EditEntityAsync("Disable")), Ui.Button(Strings.Get("S9CE78FE395F3"), () => _ = EditEntityAsync("Delete"))]);
            if (selected == "Users")
            {
                commands.Controls.Add(Ui.Button(Strings.Get("S2B5CE04BADAD"), () => _ = EditEntityAsync("Guest")));
                commands.Controls.Add(Ui.Button(Strings.Get("SD220A78FF421"), () => _ = ResetPasswordAsync()));
            }
            content.Controls.Add(entityGrid);
            content.Controls.Add(commands);
            if (selected == "Users")
            foreach (var u in configuration["users"]!.AsArray())
                entityGrid.Rows.Add(u.Text("id"), u.Text("login"), u.Text("displayName"), u.Flag("enabled") ? "Yes" : "No", string.Join(", ", u!["protocols"]!.AsArray().Select(x => x!.GetValue<string>())));
            else
            foreach (var g in configuration["groups"]!.AsArray())
                entityGrid.Rows.Add(g.Text("id"), g.Text("name"), g.Flag("disabled") ? "No" : "Yes", g.Flag("fxp") ? "Allowed" : "Off");
            entityGrid.CellDoubleClick += (_, e) => { if (e.RowIndex >= 0) _ = EditEntityAsync("Edit"); };
            return;
        }
        if (selected == "Directory Access")
        {
            var account = Ui.Choice(configuration["users"]!.AsArray().Select(u => u.Text("login")).ToArray(), "");
            var path = Ui.Text("/");
            var preview = Ui.Text("", true);
            preview.ReadOnly = true;
            preview.Height = 220;
            Ui.Field(page, Strings.Get("S7E1B0D5641F2"), account);
            Ui.Field(page, Strings.Get("S1C09F6AEAB1C"), path);
            page.Controls.Add(Ui.Button(Strings.Get("S34EF1B694902"), async () => { try { var user = configuration["users"]!.AsArray().First(u => u.Text("login") == account.Text); var rights = await engine.CallAsync("EffectiveRights", new { userId = user.Text("id"), path = path.Text }); preview.Text = string.Join(Environment.NewLine, rights!.AsObject().Select(x => $"{x.Key}: {(x.Value.Flag("allowed") ? "Allow" : "Deny")} ({x.Value.Text("source")})")); } catch (Exception ex) { Ui.Error(this, ex); } }));
            page.Controls.Add(preview);
            return;
        }
        if (selected == "Logs") page.Controls.Add(Ui.Button(Strings.Get("SCC1413BD0135"), () => _ = SettingsAsync("Logging")));
        if (selected is "Activity" or "Logs")
        {
            page.Controls.Add(Ui.Label(Strings.Get("S6A6E664D3E8B")));
            return;
        }
        page.Controls.Add(Ui.Label(selected switch
        {
            "FXP" => "Direct FXP (plain FTP, IPv4): " + (configuration["fxp"].Flag("enabled") ? "Enabled" : "Disabled"),
            "Limits" => "Sessions, bandwidth, quotas and timeouts are enforced by the engine.",
            "Startup" => !Program.Service ? "Portable mode: sign-in startup, running under your account." : "Windows service mode: startup before sign-in.",
            "Security" => "IP rules, login protection and server identities.",
            _ => "FTP, explicit and implicit FTPS, and SFTP listener settings."
        }));
        page.Controls.Add(Ui.Button(Strings.Get("S4301B5EAF60E"), () => _ = SettingsAsync(selected)));
        await Task.CompletedTask;
    }
    async Task<bool> SaveAsync(JsonObject c, Dictionary<string, string>? passwords = null)
    {
        var validation = await engine.CallAsync("ValidateConfig", new { config = c, expectedRevision = c.Number("revision"), restart = false, passwords = passwords ?? new() });
        bool restart = validation.Flag("requiresRestart");
        if (restart && !Ui.Confirm(this, Strings.Get("S0D56A7F73902")))
            return false;
        bool oldAuto = configuration.Flag("autoStart");
        var saved = await engine.CallAsync("ApplyConfig", new
        {
            config = c,
            expectedRevision = c.Number("revision"),
            restart,
            passwords = passwords ?? new()
        });
        configuration = (JsonObject)saved!;
        if (oldAuto != configuration.Flag("autoStart"))
        {
            try
            {
                await ApplyStartupAsync(configuration.Flag("autoStart"));
            }
            catch { var rollback = (JsonObject)configuration.DeepClone(); rollback["autoStart"] = oldAuto; configuration = (JsonObject)(await engine.CallAsync("ApplyConfig", new { config = rollback, expectedRevision = rollback.Number("revision"), restart = false, passwords = new Dictionary<string, string>() }))!; throw; }
        }
        await RefreshAsync(true);
        return true;
    }
    async Task SettingsAsync(string tab = "Listeners")
    {
        try
        {
            var c = (JsonObject)(await engine.CallAsync("GetConfig"))!;
            using var d = new SettingsDialog(c, engine, tab);
            if (d.ShowDialog(this) == DialogResult.OK)
                await SaveAsync(d.Result);
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    string? EntityID() => entityGrid?.CurrentRow?.Cells["id"].Value?.ToString();
    async Task EditEntityAsync(string action)
    {
        try
        {
            bool users = selected == "Users";
            string field = users ? "users" : "groups";
            string? id = EntityID();
            var c = (JsonObject)(await engine.CallAsync("GetConfig"))!;
            var array = c[field]!.AsArray();
            JsonObject? item = array.OfType<JsonObject>().FirstOrDefault(x => x.Text("id") == id);
            if (action is not ("Add" or "Guest") && item == null)
                return;
            var passwords = new Dictionary<string, string>();
            if (action == "Delete")
            {
                if (!Ui.Confirm(this, Strings.Get("S78F9532BA52A")))
                    return;
                array.Remove(item);
                await SaveAsync(c);
                return;
            }
            if (action == "Disable")
            {
                if (users) item!["enabled"] = false;
                else item!["disabled"] = true;
                await SaveAsync(c);
                return;
            }
            JsonObject draft = action is "Add" or "Guest" ? (users ? Model.Account(action == "Guest") : new JsonObject { ["id"] = Guid.NewGuid().ToString(), ["name"] = "", ["rules"] = Model.Rules(false), ["fxp"] = false }) : (JsonObject)item!.DeepClone();
            if (action == "Copy")
            {
                draft["id"] = Guid.NewGuid().ToString();
                if (users)
                {
                    draft["login"] = draft.Text("login") + "-copy";
                    draft.Remove("passwordHash");
                    draft["publicKeys"] = new JsonArray();
                    draft["enabled"] = false;
                    draft["guest"] = false;
                }
                else
                    draft["name"] = draft.Text("name") + " copy";
            }
            if (users)
            {
                using var d = new AccountDialog(draft, c["groups"]!.AsArray());
                if (d.ShowDialog(this) != DialogResult.OK)
                    return;
                draft = d.Result;
                if (d.NewPassword != null)
                    passwords[draft.Text("id")] = d.NewPassword;
            }
            else
            {
                using var d = new GroupDialog(draft);
                if (d.ShowDialog(this) != DialogResult.OK)
                    return;
                draft = d.Result;
            }
            if (action == "Edit")
                array[array.IndexOf(item!)] = draft;
            else
                array.Add(draft);
            await SaveAsync(c, passwords);
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task ResetPasswordAsync()
    {
        try
        {
            string? id = EntityID();
            if (id == null)
                return;
            string? password = Ui.Prompt(this, Strings.Get("SE0EDFEB3A71A"), Strings.Get("SE92D56F183DC"), true);
            if (password == null)
                return;
            var c = await engine.CallAsync("GetConfig");
            await engine.CallAsync("ResetPassword", new
            {
                userId = id,
                password,
                expectedRevision = c.Number("revision")
            });
            await ApplyStartupAsync(false);
            await RefreshAsync(true);
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task SetupAsync()
    {
        try
        {
            var c = (JsonObject)(await engine.CallAsync("GetConfig"))!;
            if (c.Flag("setupCompleted"))
            {
                MessageBox.Show(this, Strings.Get("SE391EB46C1DA"), Strings.Get("S627BF23CADC9"));
                return;
            }
            using var d = new SetupWizard(c, engine);
            d.ShowDialog(this);
            await RefreshAsync(true);
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task DisconnectAsync(bool abort)
    {
        try
        {
            string? id = activity.CurrentRow?.Cells["id"].Value?.ToString();
            if (id == null)
                return;
            if (!Ui.Confirm(this, abort ? "Abort this transfer? Partial files remain available for resume." : "Disconnect this session and close all of its transfers?"))
                return;
            await engine.CallAsync(abort ? "AbortTransfer" : "DisconnectSession", new
            {
                sessionId = id
            });
            await RefreshAsync();
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    IEnumerable<JsonObject> FilteredEvents() => events.Where(e => (level.SelectedIndex == 0 || e.Text("level") == level.Text) && (logProtocol.SelectedIndex == 0 || e.Text("protocol") == logProtocol.Text) && e.Text("user").Contains(logUser.Text, StringComparison.OrdinalIgnoreCase) && e.Text("sessionId").Contains(logSession.Text, StringComparison.OrdinalIgnoreCase) && (string.IsNullOrWhiteSpace(search.Text) || e.ToJsonString().Contains(search.Text, StringComparison.OrdinalIgnoreCase)));
    void RenderLogs()
    {
        logs.Rows.Clear();
        foreach (var e in FilteredEvents().TakeLast(1000))
            logs.Rows.Add(e.Text("time"), e.Text("level"), e.Text("eventId"), e.Text("user"), e.Text("protocol"), e.Text("sessionId"), e.Text("transferId"), e.Text("message"));
    }
    void ExportLogs()
    {
        if (!Ui.Confirm(this, Strings.Get("LogExportPrivacy"))) return;
        try
        {
            using var d = new SaveFileDialog { Filter = Strings.Get("SCB21C83F4FCC"), FileName = "JetFXP-Server-logs.jsonl" };
            if (d.ShowDialog(this) != DialogResult.OK)
                return;
            var rows = FilteredEvents().ToArray();
            string Csv(string s) => "\"" + s.Replace("\"", "\"\"") + "\"";
            string text = d.FilterIndex switch
            {
                2 => "Time,Level,Event,Session,User,IP,Protocol,Transfer,FXP role,FXP peer,Message\r\n" + string.Join("\r\n", rows.Select(e => string.Join(",", new[] { "time", "level", "eventId", "sessionId", "user", "ip", "protocol", "transferId", "fxpRole", "fxpPeer", "message" }.Select(k => Csv(e.Text(k)))))),
                3 => string.Join(Environment.NewLine, rows.Select(e => $"{e.Text("time")} {e.Text("level")} {e.Text("eventId")} {e.Text("message")}")),
                _ => string.Join(Environment.NewLine, rows.Select(e => e.ToJsonString()))
            };
            File.WriteAllText(d.FileName, text, new UTF8Encoding(false));
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task BackupAsync()
    {
        try
        {
            using var d = new SaveFileDialog { Filter = Strings.Get("S9075A51423AA"), FileName = "JetFXP-Server-configuration.jetfxpbackup" };
            if (d.ShowDialog(this) != DialogResult.OK)
                return;
            var result = await engine.CallAsync("Backup");
            await File.WriteAllBytesAsync(d.FileName, Convert.FromBase64String(result!.GetValue<string>()));
            MessageBox.Show(this, Strings.Get("S2848C98815A4"), Strings.Get("S627BF23CADC9"));
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task RecoverAsync()
    {
        try {
            var recovery = await engine.CallAsync("GetRecovery");
            if (!recovery.Flag("backupAvailable")) throw new IOException(recovery.Text("backupError"));
            var backup = recovery?["backup"];
            if (!Ui.Confirm(this, Strings.Format("S95DB005183BC", backup.Number("revision"), backup?["users"]?.AsArray().Count ?? 0))) return;
            await engine.CallAsync("RecoverBackup");
            await ApplyStartupAsync(false);
            await RefreshAsync(true);
        } catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task RestoreAsync()
    {
        try
        {
            if (status.Text("state") == "Running")
                throw new InvalidOperationException(Strings.Get("S24959AFE2213"));
            using var d = new OpenFileDialog { Filter = Strings.Get("S9075A51423AA") };
            if (d.ShowDialog(this) != DialogResult.OK || !Ui.Confirm(this, Strings.Get("SB8D0F760B7A2")))
                return;
            var c = status.Text("state") == "RecoveryRequired" ? null : await engine.CallAsync("GetConfig");
            await engine.CallAsync("Restore", new
            {
                data = Convert.ToBase64String(await File.ReadAllBytesAsync(d.FileName)),
                expectedRevision = c.Number("revision")
            });
            await ApplyStartupAsync(false);
            await RefreshAsync(true);
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
    async Task ApplyStartupAsync(bool enabled)
    {
        if (!Program.Service)
        {
            using var key = Registry.CurrentUser.CreateSubKey(@"Software\Microsoft\Windows\CurrentVersion\Run");
            if (enabled)
                key.SetValue("JetFXP-Server", $"\"{Program.Engine}\" --data \"{Program.Data}\" --background");
            else
                key.DeleteValue("JetFXP-Server", false);
        }
        else
        {
            var p = new ProcessStartInfo("sc.exe") { UseShellExecute = true, Verb = "runas" };
            p.ArgumentList.Add("config");
            p.ArgumentList.Add("JetFXP-Server");
            p.ArgumentList.Add("start=");
            p.ArgumentList.Add(enabled ? "delayed-auto" : "demand");
            using var process = Process.Start(p) ?? throw new IOException(Strings.Get("SD8F2A69EF645"));
            await process.WaitForExitAsync();
            if (process.ExitCode != 0)
                throw new IOException(Strings.Get("S00734D283D03"));
        }
    }
    void About()
    {
        using var f = Ui.Dialog(Strings.Get("S2EA172B4E000"), new Size(590, 510));
        var body = Ui.Stack();
        var title = Ui.Label(Strings.Get("S627BF23CADC9"));
        title.Font = new Font(Font.FontFamily, 23, FontStyle.Bold);
        body.Controls.Add(new PictureBox { Image = Icon!.ToBitmap(), Size = new Size(48, 48), SizeMode = PictureBoxSizeMode.Zoom });
        body.Controls.Add(title);
        string version = Assembly.GetExecutingAssembly().GetCustomAttribute<AssemblyInformationalVersionAttribute>()?.InformationalVersion.Split('+')[0] ?? "Unknown";
        body.Controls.Add(Ui.Label(Strings.Format("S056540E6A2E2", version)));
        body.Controls.Add(Ui.Label(Strings.Get("SB476D455450A")));
        var website = new LinkLabel { Text = Strings.Get("S0FA0689DF139"), AutoSize = true, Margin = new Padding(4) };
        website.LinkClicked += (_, _) => Program.OpenWebsite();
        body.Controls.Add(website);
        body.Controls.Add(Ui.Label(Strings.Get("SBCF689E22D9E")));
        body.Controls.Add(Ui.Row(Ui.Button(Strings.Get("S8FADBC8DE273"), () => Program.OpenDocument("THIRD_PARTY_NOTICES.txt")), Ui.Button(Strings.Get("SABB2896DC3C2"), () => Program.OpenDocument("LICENSE")), Ui.Button(Strings.Get("S7D9EB7ACB13E"), f.Close)));
        f.Controls.Add(body);
        f.ShowDialog(this);
    }
    async void ClosingAsync(object? sender, FormClosingEventArgs e)
    {
        if (exiting)
            return;
        if (!Program.Service && status.Text("state") == "Running")
        {
            e.Cancel = true;
            var choice = MessageBox.Show(this, Strings.Get("S34033D5F933A"), Strings.Get("SEA680202C995"), MessageBoxButtons.YesNoCancel, MessageBoxIcon.Question);
            if (choice == DialogResult.Cancel)
                return;
            if (choice == DialogResult.No)
            {
                try
                {
                    await engine.CallAsync("Shutdown");
                }
                catch (Exception ex) { Ui.Error(this, ex); return; }
            }
            exiting = true;
            Close();
            return;
        }
        if (!Program.Service && !exiting && status.Text("state") != "Running") {
            e.Cancel = true;
            try { await engine.CallAsync("Shutdown"); } catch (Exception ex) when (ex is IOException or TimeoutException or OperationCanceledException or InvalidOperationException) { }
            exiting = true; timer.Stop(); tray.Visible = false; tray.Dispose(); Close(); return;
        }
        timer.Stop();
        tray.Visible = false;
        tray.Dispose();
        exiting = true;
    }
}
