using System.Text.Json.Nodes;
using JetFXP.Server.Contracts;
namespace JetFXP.Server.Desktop;

internal static class Ui
{
    internal static Button Button(string text, Action? click = null)
    {
        var b = new Button { Text = Strings.Text(text), AutoSize = true, MinimumSize = new Size(92, 30), Margin = new Padding(4), AccessibleName = Strings.Text(text) };
        if (click != null)
            b.Click += (_, _) => click();
        return b;
    }
    internal static Label Label(string text) => new() { Text = Strings.Text(text), AutoSize = true, ForeColor = Artwork.Ink, Margin = new Padding(4, 8, 4, 8), MaximumSize = new Size(900, 0) };
    internal static TextBox Text(string value = "", bool multiline = false) => new() { Text = value, Width = 440, Multiline = multiline, Height = multiline ? 100 : 26, ScrollBars = multiline ? ScrollBars.Vertical : ScrollBars.None, Margin = new Padding(4) };
    internal static ComboBox Choice(string[] choices, string current)
    {
        var c = new ComboBox { DropDownStyle = ComboBoxStyle.DropDownList, Width = 230, Margin = new Padding(4) };
        c.Items.AddRange(choices);
        c.SelectedItem = current;
        if (c.SelectedIndex < 0 && c.Items.Count > 0)
            c.SelectedIndex = 0;
        return c;
    }
    internal static NumericUpDown Number(long value, int min = 0, decimal max = 1000000000) => new() { Minimum = min, Maximum = max, Value = Math.Clamp((decimal)value, min, max), Width = 180, ThousandsSeparator = true, Margin = new Padding(4) };
    internal static CheckBox Check(string text, bool value) => new() { Text = Strings.Text(text), Checked = value, AutoSize = true, Margin = new Padding(4, 8, 4, 8), AccessibleName = Strings.Text(text) };
    internal static FlowLayoutPanel Stack() => new() { Dock = DockStyle.Fill, FlowDirection = FlowDirection.TopDown, WrapContents = false, AutoScroll = true, Padding = new Padding(20), BackColor = Artwork.Panel };
    internal static FlowLayoutPanel Row(params Control[] controls)
    {
        var f = new FlowLayoutPanel { AutoSize = true, WrapContents = true, Margin = new Padding(0) };
        f.Controls.AddRange(controls);
        return f;
    }
    internal static void Field(Control parent, string label, Control input)
    {
        input.AccessibleName = Strings.Text(label);
        parent.Controls.Add(Label(label));
        parent.Controls.Add(input);
    }
    internal static DataGridView Grid(params (string Name, string Title)[] cols)
    {
        var g = new DataGridView { Dock = DockStyle.Fill, ReadOnly = true, AllowUserToAddRows = false, AllowUserToDeleteRows = false, AutoSizeColumnsMode = DataGridViewAutoSizeColumnsMode.Fill, RowHeadersVisible = false, SelectionMode = DataGridViewSelectionMode.FullRowSelect, MultiSelect = false, BackgroundColor = Color.White, BorderStyle = BorderStyle.None, AutoGenerateColumns = false, AccessibleName = Strings.Get("S47A84E92D5B2") };
        g.EnableHeadersVisualStyles = false;
        g.ColumnHeadersDefaultCellStyle.BackColor = Artwork.Bar;
        g.ColumnHeadersDefaultCellStyle.ForeColor = Artwork.Ink;
        g.DefaultCellStyle.SelectionBackColor = Color.FromArgb(207, 229, 232);
        g.DefaultCellStyle.SelectionForeColor = Artwork.Ink;
        foreach (var c in cols)
            g.Columns.Add(c.Name, Strings.Text(c.Title));
        return g;
    }
    internal static DataGridView Editable(params (string Name, string Title)[] cols)
    {
        var g = Grid(cols);
        g.ReadOnly = false;
        g.AllowUserToAddRows = true;
        g.AllowUserToDeleteRows = true;
        g.Dock = DockStyle.Fill;
        return g;
    }
    internal static string Cell(DataGridViewRow r, string key) => r.Cells[key].Value?.ToString()?.Trim() ?? "";
    internal static Form Dialog(string title, Size? size = null) => new() { Text = Strings.Text(title), Size = size ?? new Size(740, 600), MinimumSize = new Size(620, 480), StartPosition = FormStartPosition.CenterParent, Icon = Artwork.WindowIcon(), ShowInTaskbar = false, BackColor = Artwork.Panel };
    internal static bool Confirm(IWin32Window owner, string message) => MessageBox.Show(owner, message, Strings.Get("S627BF23CADC9"), MessageBoxButtons.YesNo, MessageBoxIcon.Warning, MessageBoxDefaultButton.Button2) == DialogResult.Yes;
    internal static void Error(IWin32Window owner, Exception ex) => MessageBox.Show(owner, ex.Message, Strings.Get("S627BF23CADC9"), MessageBoxButtons.OK, MessageBoxIcon.Error);
    internal static JsonArray ReadLines(TextBox box) => Model.Strings(box.Lines.SelectMany(x => x.Split(',')));
    internal static string Lines(JsonNode? n) => n is JsonArray a ? string.Join(Environment.NewLine, a.Select(x => x?.GetValue<string>())) : "";
    internal static Control FolderField(TextBox path)
    {
        var b = Button(Strings.Get("S93C6B664DCE6"), () => { using var d = new FolderBrowserDialog { Description = Strings.Get("S87EC6D1E45AA"), UseDescriptionForTitle = true }; if (d.ShowDialog() == DialogResult.OK) path.Text = d.SelectedPath; });
        return Row(path, b);
    }
    internal static JsonArray Rules(DataGridView g)
    {
        var result = new JsonArray();
        foreach (DataGridViewRow row in g.Rows)
        {
            if (row.IsNewRow)
                continue;
            var rights = new JsonObject();
            foreach (string right in Model.Rights)
                rights[right] = Cell(row, right) is "Allow" or "Deny" ? Cell(row, right) : "Inherit";
            result.Add(new JsonObject { ["path"] = Cell(row, "path"), ["inherit"] = row.Cells["inherit"].Value is true, ["rights"] = rights });
        }
        return result;
    }
    internal static DataGridView RightsGrid(JsonNode? rules)
    {
        var g = Editable(("path", "Virtual path"));
        g.Columns[0].Width = 160;
        g.AutoSizeColumnsMode = DataGridViewAutoSizeColumnsMode.None;
        g.Columns.Add(new DataGridViewCheckBoxColumn { Name = "inherit", HeaderText = Strings.Get("S3583A358A585"), Width = 70 });
        foreach (string r in Model.Rights)
        {
            var col = new DataGridViewComboBoxColumn { Name = r, HeaderText = r, Width = 110 };
            col.Items.AddRange("Inherit", "Allow", "Deny");
            g.Columns.Add(col);
        }
        if (rules is JsonArray a)
        foreach (var rule in a)
        {
            object[] values = [rule.Text("path"), rule.Flag("inherit"), .. Model.Rights.Select(r => (object)(rule!["rights"].Text(r, "Inherit")))];
            g.Rows.Add(values);
        }
        return g;
    }
    internal static string? Prompt(IWin32Window owner, string title, string label, bool secret = false)
    {
        using var f = Dialog(title, new Size(640, 480));
        var body = Stack();
        var t = Text();
        t.UseSystemPasswordChar = secret;
        Field(body, label, t);
        var ok = Button(Strings.Get("S565339BC4D33"));
        ok.DialogResult = DialogResult.OK;
        var cancel = Button(Strings.Get("S19766ED6CCB2"));
        cancel.DialogResult = DialogResult.Cancel;
        body.Controls.Add(Row(ok, cancel));
        f.Controls.Add(body);
        f.AcceptButton = ok;
        f.CancelButton = cancel;
        return f.ShowDialog(owner) == DialogResult.OK ? t.Text : null;
    }
}
