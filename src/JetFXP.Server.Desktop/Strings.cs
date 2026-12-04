using System.Globalization;
using System.Resources;
using System.Security.Cryptography;
using System.Text;

namespace JetFXP.Server.Desktop;

internal static class Strings
{
    static readonly ResourceManager Resources = new("JetFXP.Server.Desktop.Strings", typeof(Strings).Assembly);
    internal static string Get(string key) => Resources.GetString(key, CultureInfo.CurrentUICulture) ?? throw new MissingManifestResourceException(key);
    internal static string Format(string key, params object?[] values) => string.Format(CultureInfo.CurrentCulture, Get(key), values);
    // Dynamic captions share the catalog; protocol names and configuration keys stay invariant.
    internal static string Text(string english) => Resources.GetString("S" + Convert.ToHexString(SHA256.HashData(Encoding.UTF8.GetBytes(english)))[..12], CultureInfo.CurrentUICulture) ?? english;
}
