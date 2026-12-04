using System.Text.Json.Nodes;
using JetFXP.Server.Contracts;
namespace JetFXP.Server.Desktop;

internal sealed class AccountDialog : Form
{
    public JsonObject Result
    {
        get; private set;
    }
    public string? NewPassword
    {
        get; private set;
    }
    readonly TextBox login, display, password, keys, allow, deny;
    readonly CheckBox enabled, fxp; readonly ComboBox auth, group; readonly CheckedListBox protocols;
    readonly NumericUpDown sessions, rate, quota; readonly DataGridView mounts, rights; readonly bool guest;
    public AccountDialog(JsonObject account, JsonArray groups)
    {
        Result = (JsonObject)account.DeepClone();
        guest = account.Flag("guest");
        Text = guest ? "Guest account" : "User account";
        Size = new Size(980, 700);
        MinimumSize = new Size(800, 600);
        StartPosition = FormStartPosition.CenterParent;
        Icon = Artwork.WindowIcon();
        ShowInTaskbar = false;
        var tabs = new TabControl { Dock = DockStyle.Fill };
        FlowLayoutPanel Tab(string name)
        {
            var page = new TabPage(name);
            var b = Ui.Stack();
            page.Controls.Add(b);
            tabs.TabPages.Add(page);
            return b;
        }
        var info = Tab(Strings.Get("S7E1B0D5641F2"));
        login = Ui.Text(account.Text("login"));
        login.ReadOnly = guest;
        display = Ui.Text(account.Text("displayName"));
        password = Ui.Text();
        password.UseSystemPasswordChar = true;
        enabled = Ui.Check(Strings.Get("S26582B656DCF"), account.Flag("enabled"));
        auth = Ui.Choice(["Password", "Key", "Either"], account.Text("authMode", "Password"));
        group = Ui.Choice(["No group", .. groups.Select(g => g.Text("name"))], "No group");
        group.Tag = groups;
        for (int i = 0; i < groups.Count; i++)
        if (groups[i].Text("id") == account.Text("groupId"))
            group.SelectedIndex = i + 1;
        Ui.Field(info, Strings.Get("SAAEB69319106"), login);
        Ui.Field(info, Strings.Get("S2B7F6A84DE91"), display);
        info.Controls.Add(enabled);
        Ui.Field(info, Strings.Get("SFA79D090923E"), group);
        Ui.Field(info, Strings.Get("S66880D2D8216"), auth);
        Ui.Field(info, Strings.Get("S5E9522BA671E"), password);
        if (guest)
        {
            password.Enabled = false;
            auth.Enabled = false;
            info.Controls.Add(Ui.Label(Strings.Get("S011F8F8DB656")));
        }
        var pathsPage = new TabPage(Strings.Get("S1B753D3D18DA"));
        var mountBody = new Panel { Dock = DockStyle.Fill, Padding = new Padding(12) };
        mounts = Ui.Editable(("virtualPath", "Virtual path"), ("physicalRoot", "Local NTFS folder"));
        if (account["mounts"] is JsonArray ma)
        foreach (var m in ma)
            mounts.Rows.Add(m.Text("virtualPath"), m.Text("physicalRoot"));
        var mountTools = new FlowLayoutPanel { Dock = DockStyle.Top, Height = 42 };
        mountTools.Controls.Add(Ui.Button(Strings.Get("SFB227B5FF513"), () => { using var f = new FolderBrowserDialog(); if (f.ShowDialog(this) == DialogResult.OK) mounts.Rows.Add(mounts.Rows.Cast<DataGridViewRow>().Count(r => !r.IsNewRow) == 0 ? "/" : "/new", f.SelectedPath); }));
        mountBody.Controls.Add(mounts);
        mountBody.Controls.Add(mountTools);
        pathsPage.Controls.Add(mountBody);
        tabs.TabPages.Add(pathsPage);
        var rightsPage = new TabPage(Strings.Get("S3B2EFAF52C83"));
        rights = Ui.RightsGrid(account["rules"]);
        rightsPage.Controls.Add(rights);
        var note = Ui.Label(Strings.Get("SE59A7872967A"));
        note.Dock = DockStyle.Top;
        note.Height = 40;
        rightsPage.Controls.Add(note);
        tabs.TabPages.Add(rightsPage);
        var prot = Tab(Strings.Get("S60F6B29EA1A6"));
        protocols = new CheckedListBox { Width = 440, Height = 80, CheckOnClick = true };
        foreach (string p in new[] { "Ftp", "Ftps", "Sftp" })
        {
            if (guest && p == "Sftp")
                continue;
            protocols.Items.Add(p, account["protocols"] is JsonArray pa && pa.Any(x => x?.GetValue<string>() == p));
        }
        Ui.Field(prot, Strings.Get("SCD467C62A276"), protocols);
        keys = Ui.Text(Ui.Lines(account["publicKeys"]), true);
        keys.Width = 780;
        keys.Height = 180;
        keys.Enabled = !guest;
        Ui.Field(prot, Strings.Get("S35BA56AED1E3"), keys);
        fxp = Ui.Check(Strings.Get("SA0B11345F616"), account.Flag("fxp"));
        fxp.Enabled = !guest;
        prot.Controls.Add(fxp);
        prot.Controls.Add(Ui.Label(Strings.Get("S5ED7780BF4EA")));
        var limits = Tab(Strings.Get("SFA618F129907"));
        sessions = Ui.Number(account.Number("maxSessions"), 0, 1000);
        rate = Ui.Number(account.Number("rateKiB"));
        quota = Ui.Number(account.Number("quotaMiB"));
        Ui.Field(limits, Strings.Get("S9A06AA08539B"), sessions);
        Ui.Field(limits, Strings.Get("S6750AD4F09B0"), rate);
        Ui.Field(limits, Strings.Get("S57A5CE9121D4"), quota);
        allow = Ui.Text(Ui.Lines(account["ipAccess"]?["allow"]), true);
        deny = Ui.Text(Ui.Lines(account["ipAccess"]?["deny"]), true);
        Ui.Field(limits, Strings.Get("S93880F80BCED"), allow);
        Ui.Field(limits, Strings.Get("S012BABEC1E59"), deny);
        var footer = new FlowLayoutPanel { Dock = DockStyle.Bottom, Height = 48, FlowDirection = FlowDirection.RightToLeft, BackColor = Artwork.Bar };
        var save = Ui.Button(Strings.Get("S1509F561F241"), Save);
        var cancel = Ui.Button(Strings.Get("S19766ED6CCB2"));
        cancel.DialogResult = DialogResult.Cancel;
        footer.Controls.AddRange([cancel, save]);
        Controls.Add(tabs);
        Controls.Add(footer);
        AcceptButton = save;
        CancelButton = cancel;
    }
    void Save()
    {
        try
        {
            mounts.EndEdit();
            rights.EndEdit();
            if (string.IsNullOrWhiteSpace(login.Text))
                throw new InvalidOperationException(Strings.Get("S0BAE6108772D"));
            if (password.Text.Length > 0 && password.Text.EnumerateRunes().Count() < 12)
                throw new InvalidOperationException(Strings.Get("S618B57689FC1"));
            if (fxp.Checked && !Result.Flag("fxp") && !Ui.Confirm(this, Strings.Get("S8DE5ECBD30F8")))
                return;
            Result["login"] = login.Text.Trim();
            Result["displayName"] = display.Text;
            Result["enabled"] = enabled.Checked;
            Result["authMode"] = auth.Text;
            var groups = (JsonArray)group.Tag!;
            Result["groupId"] = group.SelectedIndex > 0 ? groups[group.SelectedIndex - 1].Text("id") : "";
            Result["rules"] = Ui.Rules(rights);
            var ma = new JsonArray();
            foreach (DataGridViewRow r in mounts.Rows)
            {
                if (!r.IsNewRow)
                    ma.Add(new JsonObject { ["virtualPath"] = Ui.Cell(r, "virtualPath"), ["physicalRoot"] = Ui.Cell(r, "physicalRoot") });
            }
            Result["mounts"] = ma;
            Result["protocols"] = Model.Strings(protocols.CheckedItems.Cast<string>());
            Result["publicKeys"] = Model.Strings(keys.Lines);
            Result["fxp"] = fxp.Checked;
            Result["maxSessions"] = (int)sessions.Value;
            Result["rateKiB"] = (long)rate.Value;
            Result["quotaMiB"] = (long)quota.Value;
            Result["ipAccess"] = new JsonObject { ["allow"] = Ui.ReadLines(allow), ["deny"] = Ui.ReadLines(deny) };
            NewPassword = string.IsNullOrEmpty(password.Text) ? null : password.Text;
            DialogResult = DialogResult.OK;
            Close();
        }
        catch (Exception ex) { Ui.Error(this, ex); }
    }
}
internal sealed class GroupDialog : Form
{
    public JsonObject Result
    {
        get; private set;
    }
    public GroupDialog(JsonObject group)
    {
        Result = (JsonObject)group.DeepClone();
        Text = Strings.Get("S34CA0E766088");
        Size = new Size(980, 580);
        StartPosition = FormStartPosition.CenterParent;
        Icon = Artwork.WindowIcon();
        var name = Ui.Text(group.Text("name"));
        var fxp = Ui.Check(Strings.Get("S2CEBC82A5CB9"), group.Flag("fxp"));
        var enabled = Ui.Check(Strings.Get("S141E40E9DD8A"), !group.Flag("disabled"));
        var header = Ui.Row(Ui.Label(Strings.Get("S762EBB70EF0E")), name, fxp, enabled);
        header.Dock = DockStyle.Top;
        header.Height = 55;
        var rights = Ui.RightsGrid(group["rules"]);
        var footer = new FlowLayoutPanel { Dock = DockStyle.Bottom, Height = 45, FlowDirection = FlowDirection.RightToLeft };
        var cancel = Ui.Button(Strings.Get("S19766ED6CCB2"));
        cancel.DialogResult = DialogResult.Cancel;
        var save = Ui.Button(Strings.Get("S1509F561F241"), () => { rights.EndEdit(); if (string.IsNullOrWhiteSpace(name.Text)) { MessageBox.Show(this, Strings.Get("S505437FD8193")); return; } if (fxp.Checked && !group.Flag("fxp") && !Ui.Confirm(this, Strings.Get("SF12BC2F10C4E"))) return; Result["disabled"] = !enabled.Checked; Result["name"] = name.Text.Trim(); Result["fxp"] = fxp.Checked; Result["rules"] = Ui.Rules(rights); DialogResult = DialogResult.OK; });
        footer.Controls.AddRange([cancel, save]);
        Controls.Add(rights);
        Controls.Add(header);
        Controls.Add(footer);
        AcceptButton = save;
        CancelButton = cancel;
    }
}
