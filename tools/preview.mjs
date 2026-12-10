// Previews the production frontend bundle in a real browser against JSON
// fixtures dumped by tools/dumpfixtures (the engine's own wire payloads), so
// behaviour can be inspected and diffed without booting the Wails shell.
//
// Usage: node tools/preview.mjs [port]
//   builds nothing — expects frontend/dist to exist (npm run build)
import { createServer } from "node:http";
import { readFile, stat } from "node:fs/promises";
import { extname, join, normalize } from "node:path";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("../", import.meta.url));
const dist = join(root, "frontend/dist");
const fixtures = join(root, "frontend/public/fixtures");
const port = Number(process.argv[2] ?? 8792);

const TYPES = {
  ".html": "text/html; charset=utf-8",
  ".js": "text/javascript; charset=utf-8",
  ".css": "text/css; charset=utf-8",
  ".json": "application/json; charset=utf-8",
  ".svg": "image/svg+xml",
  ".png": "image/png",
};

/**
 * Bridges the fixture files onto the Wails globals. Method names are matched
 * case-insensitively against the fixture basename, mirroring
 * `window.go.main.App.<Method>`.
 */
const PREVIEW_SCRIPT = `
<script>
(function () {
  var F = {};
  function load(name) {
    var xhr = new XMLHttpRequest();
    xhr.open("GET", "/fixtures/" + name + ".json", false);
    xhr.send(null);
    return xhr.status === 200 ? JSON.parse(xhr.responseText) : null;
  }
  ["connections","snapshots","branches","health","storage","settings","appinfo","diff","erd"]
    .forEach(function (n) { F[n] = load(n); });

  var LIVE_DB = window.__previewLive || null;
  var STATIC = {
    getconnections: F.connections,
    getsnapshots: F.snapshots,
    getbranches: F.branches,
    getconnectionhealth: F.health,
    refreshhealth: F.health,
    getstoragestats: F.storage,
    getsettings: F.settings,
    getappinfo: F.appinfo,
    geterddata: F.erd,
    detectlocaldatabases: { databases: [], tools: [], stacks: [], dockerVersion: "", dockerError: "", scannedAt: "", durationMs: 0 },
  };
  function call(name) {
    return function () {
      var key = name.toLowerCase();
      if (key === "comparesnapshots") {
        return Promise.resolve(F.diff);
      }
      if (key === "getsnapshots" && LIVE_DB) {
        return Promise.resolve(LIVE_DB);
      }
      if (Object.prototype.hasOwnProperty.call(STATIC, key)) {
        return Promise.resolve(STATIC[key]);
      }
      return Promise.resolve(null);
    };
  }
  window.go = { main: { App: new Proxy({}, { get: function (_t, p) { return call(String(p)); } }) } };
  window.runtime = new Proxy({ EventsOn: function () { return function () {}; }, EventsOff: function () {}, EventsEmit: function () {} }, { get: function (t, p) { return t[p] || function () {}; } });
})();
</script>
`;

async function serve(res, file) {
  try {
    const body = await readFile(file);
    res.writeHead(200, { "content-type": TYPES[extname(file)] ?? "application/octet-stream" });
    res.end(body);
  } catch {
    res.writeHead(404).end("not found");
  }
}

createServer(async (req, res) => {
  const url = new URL(req.url, "http://local");
  const path = url.pathname.replace(/^\/+/, "");
  if (path.startsWith("fixtures/")) {
    return serve(res, join(fixtures, path.slice("fixtures/".length)));
  }
  if (path === "" || path === "index.html" || path === "preview.html") {
    const html = await readFile(join(dist, "index.html"), "utf8");
    res.writeHead(200, { "content-type": TYPES[".html"] });
    return res.end(html.replace("<head>", "<head>" + PREVIEW_SCRIPT));
  }
  const target = join(dist, normalize(path));
  const info = await stat(target).catch(() => null);
  if (info?.isFile()) return serve(res, target);
  res.writeHead(404).end("not found");
}).listen(port, "127.0.0.1", () => {
  console.log(`preview on http://127.0.0.1:${port}/preview.html`);
});
