using System.Drawing.Drawing2D;
using System.Reflection;

namespace JetFXP.Server.Desktop;

internal static class Artwork
{
    internal static readonly Color Ink = Color.FromArgb(31, 43, 53);
    internal static readonly Color Subtle = Color.FromArgb(77, 91, 103);
    internal static readonly Color Panel = Color.FromArgb(243, 246, 248);
    internal static readonly Color Bar = Color.FromArgb(232, 238, 242);
    internal static readonly Color Divider = Color.FromArgb(194, 205, 213);
    internal static readonly Color Accent = Color.FromArgb(30, 101, 112);
    internal static readonly Color Success = Color.FromArgb(27, 109, 62);
    internal static readonly Color Danger = Color.FromArgb(156, 38, 31);
    internal static readonly Color Warning = Color.FromArgb(126, 81, 18);

    internal static Icon WindowIcon()
    {
        using var stream = Assembly.GetExecutingAssembly().GetManifestResourceStream("JetFXP.Icon")!;
        using var icon = new Icon(stream);
        return (Icon)icon.Clone();
    }

    internal static Bitmap Symbol(string name, int size = 20)
    {
        var bitmap = new Bitmap(size, size);
        using var g = Graphics.FromImage(bitmap);
        g.SmoothingMode = SmoothingMode.AntiAlias;
        g.ScaleTransform(size / 20f, size / 20f);
        using var stroke = new Pen(Accent, 1.7f)
        {
            StartCap = LineCap.Round,
            EndCap = LineCap.Round,
            LineJoin = LineJoin.Round
        };
        using var fill = new SolidBrush(Accent);
        void Line(params PointF[] points) => g.DrawLines(stroke, points);
        switch (name)
        {
            case "connect":
                Line(new(7, 2), new(7, 6), new(4, 6), new(4, 9), new(7, 12), new(12, 12),
                    new(15, 9), new(15, 6), new(12, 6), new(12, 2));
                Line(new(9.5f, 12), new(9.5f, 17), new(16, 17));
                break;
            case "disconnect":
                g.DrawEllipse(stroke, 3, 3, 14, 14);
                Line(new(5, 15), new(15, 5));
                break;
            case "sites":
                g.DrawRectangle(stroke, 3, 4, 14, 5);
                g.DrawRectangle(stroke, 3, 11, 14, 5);
                g.FillEllipse(fill, 5, 5.5f, 2, 2);
                g.FillEllipse(fill, 5, 12.5f, 2, 2);
                break;
            case "refresh":
                g.DrawArc(stroke, 4, 4, 12, 12, 12, 305);
                Line(new(15, 2), new(16, 7), new(11, 7));
                break;
            case "transfer":
                Line(new(3, 7), new(16, 7), new(13, 4));
                Line(new(16, 13), new(3, 13), new(6, 16));
                break;
            case "queue":
                Line(new(4, 5), new(16, 5));
                Line(new(4, 10), new(16, 10));
                Line(new(4, 15), new(12, 15));
                break;
            case "back":
                Line(new(15, 10), new(5, 10), new(9, 6));
                Line(new(5, 10), new(9, 14));
                break;
            case "up":
                Line(new(10, 16), new(10, 5), new(5, 10));
                Line(new(10, 5), new(15, 10));
                break;
            case "folder":
                {
                    using var gold = new SolidBrush(Color.FromArgb(245, 196, 87));
                    using var edge = new Pen(Color.FromArgb(126, 85, 24), 1.5f) { LineJoin = LineJoin.Round };
                    PointF[] folder = [new(2.5f, 5), new(8, 5), new(10, 7.5f), new(17.5f, 7.5f),
                    new(17.5f, 16.5f), new(2.5f, 16.5f)];
                    g.FillPolygon(gold, folder);
                    g.DrawPolygon(edge, folder);
                    break;
                }
            case "link":
                g.DrawArc(stroke, 2, 7, 10, 8, 45, 265);
                g.DrawArc(stroke, 8, 5, 10, 8, 225, 265);
                Line(new(7, 12), new(13, 8));
                break;
            default:
                {
                    using var paper = new SolidBrush(Color.FromArgb(248, 253, 254));
                    PointF[] page = [new(4.5f, 2.5f), new(11, 2.5f), new(15.5f, 7), new(15.5f, 17.5f), new(4.5f, 17.5f)];
                    g.FillPolygon(paper, page);
                    g.DrawPolygon(stroke, page);
                    Line(new(11, 3), new(11, 7), new(15, 7));
                    Line(new(8, 10), new(12, 10));
                    Line(new(8, 13), new(12, 13));
                    break;
                }
        }
        return bitmap;
    }

    internal sealed class StripColors : ProfessionalColorTable
    {
        public override Color ToolStripGradientBegin => Bar;
        public override Color ToolStripGradientMiddle => Bar;
        public override Color ToolStripGradientEnd => Bar;
        public override Color MenuStripGradientBegin => SystemColors.Control;
        public override Color MenuStripGradientEnd => SystemColors.Control;
        public override Color ToolStripBorder => Divider;
    }
}
