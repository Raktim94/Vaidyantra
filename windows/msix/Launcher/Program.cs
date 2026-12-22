using System.Diagnostics;
using System.Net;
using System.Net.Sockets;
using System.Security.Cryptography;
using System.Text;
using Microsoft.Web.WebView2.Core;
using Microsoft.Web.WebView2.WinForms;

namespace Vaidyantra.Launcher;

// Vaidyantra desktop host: starts a private PostgreSQL and the Go server on
// loopback, then shows the staff workspace in WebView2. Everything the launcher
// writes under %LOCALAPPDATA% is done by a child process: inside an MSIX the
// launcher's own writes are redirected to the package cache, while children
// (initdb, postgres, the server) see the real folder.
internal static class Program
{
    [STAThread]
    private static int Main()
    {
        using var mutex = new Mutex(true, @"Local\Vaidyantra.Desktop.Single", out var first);
        if (!first) return 0;
        ApplicationConfiguration.Initialize();
        try
        {
            Application.Run(new MainForm());
            return 0;
        }
        catch (Exception ex)
        {
            ErrorForm.Show(ex.ToString());
            return 1;
        }
    }
}

internal sealed class Paths
{
    public readonly string Root = AppContext.BaseDirectory.TrimEnd('\\');
    public string Server => Path.Combine(Root, "server", "front-desk.exe");
    public string Web => Path.Combine(Root, "server", "web");
    public string PgSource => Path.Combine(Root, "postgres");
    public string PgRuntime => Path.Combine(Data, "runtime", "postgres");
    public string PgBin => Path.Combine(PgRuntime, "bin");
    public readonly string Data = Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Vaidyantra");
    public string PgData => Path.Combine(Data, "pgdata");
    public string Logs => Path.Combine(Data, "logs");
    public string App => Path.Combine(Data, "app");
    public string Attachments => Path.Combine(Data, "attachments");
    public string WebView => Path.Combine(Data, "webview");
    public string Secret => Path.Combine(Data, "db-secret.txt");
}

internal static class Child
{
    // Runs a command line to completion and returns (exit code, stdout, stderr).
    public static (int Code, string Out, string Err) Run(string file, string args, IDictionary<string, string>? env = null, string? stdin = null, int timeoutMs = 120_000, bool capture = true)
    {
        var psi = new ProcessStartInfo(file, args)
        {
            UseShellExecute = false, CreateNoWindow = true,
            RedirectStandardOutput = capture, RedirectStandardError = capture,
            RedirectStandardInput = stdin != null,
        };
        if (env != null) foreach (var kv in env) psi.Environment[kv.Key] = kv.Value;
        using var p = Process.Start(psi) ?? throw new InvalidOperationException("Could not start " + file);
        var o = capture ? p.StandardOutput.ReadToEndAsync() : Task.FromResult("");
        var e = capture ? p.StandardError.ReadToEndAsync() : Task.FromResult("");
        if (stdin != null) { p.StandardInput.Write(stdin); p.StandardInput.Close(); }
        if (!p.WaitForExit(timeoutMs)) { try { p.Kill(true); } catch { } throw new TimeoutException(file + " timed out"); }
        return (p.ExitCode, o.Result, e.Result);
    }

    public static void MakeDir(string path)
    {
        Run("cmd.exe", $"/d /c if not exist \"{path}\" mkdir \"{path}\"");
        var check = Run("cmd.exe", $"/d /c if exist \"{path}\\\" (exit 0) else (exit 1)");
        if (check.Code != 0) throw new IOException("Could not create folder " + path);
    }

    public static void RemoveDir(string path) => Run("cmd.exe", $"/d /c if exist \"{path}\" rmdir /s /q \"{path}\"");

    public static bool Exists(string path) => Run("cmd.exe", $"/d /c if exist \"{path}\" (exit 0) else (exit 1)").Code == 0;

    // Writes text without placing it on a command line: the child copies stdin to the file.
    public static void WriteFile(string path, string text)
    {
        var r = Run("cmd.exe", $"/d /c findstr /r \"^\" > \"{path}\"", stdin: text + "\r\n");
        if (r.Code != 0) throw new IOException("Could not write " + path + ": " + r.Err);
    }

    public static string ReadFile(string path)
    {
        var r = Run("cmd.exe", $"/d /c if exist \"{path}\" type \"{path}\"");
        return r.Out.Trim();
    }
}

internal sealed class Backend : IDisposable
{
    private readonly Paths _p = new();
    private Process? _server;
    private bool _pgStarted;
    private string _password = "";
    public int PgPort { get; private set; }
    public int AppPort { get; private set; }
    public string Url => $"http://127.0.0.1:{AppPort}/staff/";
    public string SetupToken => Child.ReadFile(Path.Combine(_p.App, "setup-token"));
    public string LogFolder => _p.Logs;

    private static int FreePort(int preferred)
    {
        foreach (var port in new[] { preferred, 0 })
        {
            try
            {
                var l = new TcpListener(IPAddress.Loopback, port);
                l.Start();
                var chosen = ((IPEndPoint)l.LocalEndpoint).Port;
                l.Stop();
                return chosen;
            }
            catch (SocketException) { }
        }
        throw new IOException("No free local port.");
    }

    // Postgres cannot launch its own helper processes from inside the protected package folder
    // ("Access is denied"), so a copy lives under the user's data folder. A marker holding the
    // app version says the copy is complete and current; a partial or old copy is redone.
    private void EnsureRuntime(Action<string> status)
    {
        var version = Application.ProductVersion;
        var marker = Path.Combine(_p.PgRuntime, ".copy-complete");
        if (Child.Exists(marker) && Child.ReadFile(marker) == version) return;
        status("Preparing the local database (first start after install or update)…");
        Child.RemoveDir(_p.PgRuntime);
        for (var attempt = 1; ; attempt++)
        {
            var r = Child.Run("robocopy.exe", $"\"{_p.PgSource}\" \"{_p.PgRuntime}\" /E /NFL /NDL /NJH /NJS /NP /R:2 /W:1", timeoutMs: 300_000);
            if (r.Code < 8) break;                       // 0-7 are success codes
            if (attempt >= 6) throw new IOException($"Could not copy the database runtime (robocopy exit {r.Code}). Antivirus may be scanning it; try again.");
            Thread.Sleep(2000 * attempt);                 // antivirus can lock DLLs briefly
        }
        Child.WriteFile(marker, version);
    }

    public async Task StartAsync(Action<string> status)
    {
        foreach (var f in new[] { _p.Server, Path.Combine(_p.PgSource, "bin", "pg_ctl.exe"), Path.Combine(_p.Web, "staff", "index.html") })
            if (!File.Exists(f)) throw new FileNotFoundException("The installation is incomplete: " + f);
        status("Preparing folders…");
        foreach (var d in new[] { _p.Data, Path.Combine(_p.Data, "runtime"), _p.Logs, _p.App, _p.Attachments, _p.WebView }) Child.MakeDir(d);
        await Task.Run(() => EnsureRuntime(status));

        if (!Child.Exists(_p.Secret))
            Child.WriteFile(_p.Secret, Convert.ToHexString(RandomNumberGenerator.GetBytes(24)).ToLowerInvariant());
        _password = Child.ReadFile(_p.Secret);
        if (_password.Length < 32) throw new IOException("The database secret is unreadable. Run Repair.");

        PgPort = FreePort(15432);
        AppPort = FreePort(18080);
        var pgEnv = new Dictionary<string, string> { ["PGPASSWORD"] = _password };

        await Task.Run(() =>
        {
            var marker = Path.Combine(_p.PgData, ".initdb-ok");
            if (Child.Exists(_p.PgData) && !Child.Exists(marker)) { status("Repairing an unfinished setup…"); Child.RemoveDir(_p.PgData); }
            if (!Child.Exists(_p.PgData))
            {
                status("Creating the local database (first start only)…");
                var pwFile = Path.Combine(_p.Data, "pw.tmp");
                Child.WriteFile(pwFile, _password);
                var init = Child.Run(Path.Combine(_p.PgBin, "initdb.exe"), $"-D \"{_p.PgData}\" -U vaidyantra -A scram-sha-256 --pwfile=\"{pwFile}\" -E UTF8 --locale=C", timeoutMs: 300_000);
                Child.Run("cmd.exe", $"/d /c del /f /q \"{pwFile}\"");
                if (init.Code != 0) throw new IOException("initdb failed: " + init.Err + init.Out);
                Child.WriteFile(marker, "ok");
            }
            status("Starting the database…");
            // Output goes to a file inside cmd: the database keeps running after pg_ctl returns and
            // would otherwise hold our output pipes open, so the launcher would wait forever.
            var ctlLog = Path.Combine(_p.Logs, "pg_ctl.log");
            var start = Child.Run("cmd.exe",
                $"/d /s /c \"\"{Path.Combine(_p.PgBin, "pg_ctl.exe")}\" start -D \"{_p.PgData}\" -l \"{Path.Combine(_p.Logs, "postgres.log")}\" -w -t 90 -o \"-p {PgPort} -c listen_addresses=127.0.0.1 -c max_connections=40 -c shared_buffers=64MB\" > \"{ctlLog}\" 2>&1\"",
                timeoutMs: 120_000, capture: false);
            if (start.Code != 0) throw new IOException("The database did not start: " + Child.ReadFile(ctlLog));
            _pgStarted = true;
            var create = Child.Run(Path.Combine(_p.PgBin, "createdb.exe"), $"-h 127.0.0.1 -p {PgPort} -U vaidyantra frontdesk", pgEnv);
            if (create.Code != 0 && !create.Err.Contains("already exists")) throw new IOException("Could not create the database: " + create.Err);
        });

        status("Starting the server…");
        var psi = new ProcessStartInfo(_p.Server)
        {
            UseShellExecute = false, CreateNoWindow = true, WorkingDirectory = _p.App,
            RedirectStandardOutput = true, RedirectStandardError = true,
        };
        psi.Environment["DATABASE_URL"] = $"postgres://vaidyantra:{_password}@127.0.0.1:{PgPort}/frontdesk?sslmode=disable";
        psi.Environment["FRONT_DESK_LISTEN"] = $"127.0.0.1:{AppPort}";
        psi.Environment["FRONT_DESK_WEB_DIR"] = _p.Web;
        psi.Environment["FRONT_DESK_DATA_DIR"] = _p.App;
        psi.Environment["FRONT_DESK_ATTACHMENT_DIR"] = _p.Attachments;
        psi.Environment.Remove("FRONT_DESK_DEMO");
        _server = Process.Start(psi) ?? throw new InvalidOperationException("Could not start the server.");
        var log = Path.Combine(_p.Logs, "server.log");
        _server.OutputDataReceived += (_, e) => { if (e.Data != null) try { File.AppendAllText(log, e.Data + Environment.NewLine); } catch { } };
        _server.ErrorDataReceived += (_, e) => { if (e.Data != null) try { File.AppendAllText(log, e.Data + Environment.NewLine); } catch { } };
        _server.BeginOutputReadLine(); _server.BeginErrorReadLine();

        status("Waiting for the staff workspace…");
        using var http = new HttpClient { Timeout = TimeSpan.FromSeconds(3) };
        var deadline = DateTime.UtcNow.AddSeconds(90);
        while (DateTime.UtcNow < deadline)
        {
            if (_server.HasExited) throw new IOException("The server stopped (exit " + _server.ExitCode + "). See " + _p.Logs);
            try
            {
                var r = await http.GetAsync($"http://127.0.0.1:{AppPort}/staff/");
                if (r.IsSuccessStatusCode && (await http.GetAsync($"http://127.0.0.1:{AppPort}/healthz")).IsSuccessStatusCode) return;
            }
            catch { }
            await Task.Delay(400);
        }
        throw new TimeoutException("The server did not become ready in time.");
    }

    public void Dispose()
    {
        try { if (_server is { HasExited: false }) { _server.Kill(true); _server.WaitForExit(5000); } } catch { }
        if (_pgStarted)
            try { Child.Run(Path.Combine(_p.PgBin, "pg_ctl.exe"), $"stop -D \"{_p.PgData}\" -m fast -w -t 30", timeoutMs: 45_000); } catch { }
    }
}

internal sealed class MainForm : Form
{
    private readonly Backend _backend = new();
    private readonly Label _status = new() { Dock = DockStyle.Fill, TextAlign = ContentAlignment.MiddleCenter, Font = new Font("Segoe UI", 12f), ForeColor = Color.FromArgb(0x1f, 0x2d, 0x3a) };
    private WebView2? _web;

    public MainForm()
    {
        Text = "Vaidyantra";
        Icon = Icon.ExtractAssociatedIcon(Application.ExecutablePath);
        Width = 1280; Height = 820; MinimumSize = new Size(900, 600);
        StartPosition = FormStartPosition.CenterScreen;
        BackColor = Color.FromArgb(0xf7, 0xf6, 0xf3);
        Controls.Add(_status);
        _status.Text = "Starting Vaidyantra…";
        Shown += async (_, _) => await BootAsync();
        FormClosing += (_, _) => { _web?.Dispose(); _backend.Dispose(); };
    }

    private async Task BootAsync()
    {
        try
        {
            await _backend.StartAsync(s => BeginInvoke(() => _status.Text = s));
            var token = _backend.SetupToken;
            if (token.Length > 0) TokenForm.ShowToken(this, token);
            var env = await CoreWebView2Environment.CreateAsync(null, Path.Combine(Environment.GetFolderPath(Environment.SpecialFolder.LocalApplicationData), "Vaidyantra", "webview"));
            _web = new WebView2 { Dock = DockStyle.Fill };
            Controls.Add(_web);
            await _web.EnsureCoreWebView2Async(env);
            var core = _web.CoreWebView2;
            core.Settings.AreDevToolsEnabled = false;
            core.Settings.AreDefaultContextMenusEnabled = false;
            core.Settings.IsStatusBarEnabled = false;
            var origin = $"http://127.0.0.1:{_backend.AppPort}";
            core.NavigationStarting += (_, e) =>
            {
                if (!e.Uri.StartsWith(origin, StringComparison.OrdinalIgnoreCase)) e.Cancel = true;
            };
            core.NewWindowRequested += (_, e) => e.Handled = true;
            core.PermissionRequested += (_, e) => e.State = CoreWebView2PermissionState.Deny;
            core.Navigate(_backend.Url);
            _status.Visible = false;
        }
        catch (WebView2RuntimeNotFoundException)
        {
            ErrorForm.Show("Microsoft Edge WebView2 Runtime is missing. Install it from https://go.microsoft.com/fwlink/p/?LinkId=2124703 and start Vaidyantra again.");
            Close();
        }
        catch (Exception ex)
        {
            ErrorForm.Show(ex.Message + Environment.NewLine + Environment.NewLine + "Logs: " + _backend.LogFolder);
            Close();
        }
    }
}

internal sealed class TokenForm : Form
{
    public static void ShowToken(IWin32Window owner, string token)
    {
        using var f = new TokenForm(token);
        f.ShowDialog(owner);
    }

    private TokenForm(string token)
    {
        Text = "Vaidyantra first-time setup";
        FormBorderStyle = FormBorderStyle.FixedDialog; MaximizeBox = false; MinimizeBox = false;
        StartPosition = FormStartPosition.CenterParent; ClientSize = new Size(520, 190);
        var info = new Label { Left = 16, Top = 16, Width = 488, Height = 60, Text = "This is the first start. Enter this setup token on the setup page to create the first administrator account. It is shown only on this computer." };
        var box = new TextBox { Left = 16, Top = 84, Width = 488, ReadOnly = true, Text = token, Font = new Font("Consolas", 11f) };
        var copy = new Button { Left = 16, Top = 130, Width = 140, Height = 36, Text = "Copy token" };
        var ok = new Button { Left = 364, Top = 130, Width = 140, Height = 36, Text = "Continue", DialogResult = DialogResult.OK };
        copy.Click += (_, _) => { Clipboard.SetText(token); copy.Text = "Copied"; };
        Controls.AddRange(new Control[] { info, box, copy, ok });
        AcceptButton = ok;
    }
}

internal sealed class ErrorForm : Form
{
    public static void Show(string message)
    {
        using var f = new ErrorForm(message);
        f.ShowDialog();
    }

    private ErrorForm(string message)
    {
        Text = "Vaidyantra could not start";
        StartPosition = FormStartPosition.CenterScreen; ClientSize = new Size(640, 360);
        var box = new TextBox { Multiline = true, ReadOnly = true, ScrollBars = ScrollBars.Vertical, Left = 12, Top = 12, Width = 616, Height = 290, Text = message };
        var copy = new Button { Left = 12, Top = 312, Width = 180, Height = 36, Text = "Copy diagnostics" };
        var close = new Button { Left = 508, Top = 312, Width = 120, Height = 36, Text = "Close", DialogResult = DialogResult.OK };
        copy.Click += (_, _) => Clipboard.SetText(message);
        Controls.AddRange(new Control[] { box, copy, close });
        AcceptButton = close;
    }
}
