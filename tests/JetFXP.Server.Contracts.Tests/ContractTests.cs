using JetFXP.Server.Contracts;
using System.Text.Json.Nodes;
using Xunit;
namespace JetFXP.Server.Contracts.Tests;

public class ContractTests
{
    [Fact]
    public async Task SharedGoldenContractsAreReadable()
    {
        var request = JsonNode.Parse(await File.ReadAllTextAsync(Path.Combine(AppContext.BaseDirectory, "fixtures", "request.json")))!;
        using var stream = new MemoryStream();
        await Protocol.WriteAsync(stream, request, CancellationToken.None);
        stream.Position = 0;
        var received = await Protocol.ReadAsync(stream, CancellationToken.None);
        Assert.Equal("GetStatus", received.Text("method"));
        Assert.Equal("golden-1", received.Text("id"));
        var config = JsonNode.Parse(await File.ReadAllTextAsync(Path.Combine(AppContext.BaseDirectory, "fixtures", "stopped-config.json")))!;
        Assert.Equal(1, config.Number("schemaVersion"));
        Assert.False(config.Flag("autoStart"));
        Assert.False(config.Flag("setupCompleted"));
        Assert.Empty(config["users"]!.AsArray());
    }
    [Fact]
    public async Task FramesPreserveCorrelationAndUnicode()
    {
        using var stream = new MemoryStream();
        await Protocol.WriteAsync(stream, new
        {
            version = 1,
            id = "golden-1",
            method = "GetStatus",
            payload = new
            {
                path = "/ä.part"
            }
        }, CancellationToken.None);
        stream.Position = 0;
        var result = await Protocol.ReadAsync(stream, CancellationToken.None);
        Assert.Equal("golden-1", result.Text("id"));
        Assert.Equal("/ä.part", result["payload"].Text("path"));
        Assert.Equal(1, result.Number("version"));
    }
    [Theory]
    [InlineData(0)]
    [InlineData(-1)]
    [InlineData(1048577)]
    public async Task RejectsInvalidFrameLength(int length)
    {
        using var stream = new MemoryStream(BitConverter.GetBytes(length));
        await Assert.ThrowsAsync<IOException>(() => Protocol.ReadAsync(stream, CancellationToken.None));
    }
    [Fact]
    public void NewGuestHasNoElevatedRights()
    {
        var guest = Model.Account(true);
        Assert.True(guest.Flag("guest"));
        Assert.False(guest.Flag("fxp"));
        Assert.DoesNotContain("Sftp", guest["protocols"]!.AsArray().Select(x => x!.GetValue<string>()));
        Assert.Equal("Inherit", guest["rules"]![0]!["rights"].Text("delete"));
    }
}
