#!/usr/bin/env node
/**
 * build-docs.mjs — build the API docs with the official Redocly CLI.
 *
 *   each OpenAPI spec -> one self-contained HTML page (@redocly/cli)
 *   plus <out-dir>/index.html linking them
 *
 * Usage:
 *   node build-docs.mjs <spec.yaml...> -o docs [-t "Title"]
 *
 * The CLI is fetched and cached by npx on first run, so there is nothing to
 * install or maintain locally. Pages are fully offline (--inlineBundle).
 */

import { spawnSync } from "node:child_process";
import { existsSync, mkdirSync, readFileSync, readdirSync, statSync, unlinkSync, writeFileSync } from "node:fs";
import path from "node:path";

const REDOCLY = "@redocly/cli@2.87.0";
const NPX = process.platform === "win32" ? "npx.cmd" : "npx";
const EXIT_ERR = 1;

function fail(message) {
  console.error(`build-docs: error: ${message}`);
  process.exit(EXIT_ERR);
}

const HTML_ESCAPES = { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" };
const esc = (value) => String(value ?? "").replace(/[&<>"']/g, (ch) => HTML_ESCAPES[ch]);

function slug(value) {
  return (
    String(value)
      .toLowerCase()
      .replace(/[^a-z0-9]+/g, "-")
      .replace(/^-+|-+$/g, "") || "item"
  );
}

function relFromCwd(file) {
  return path.relative(process.cwd(), file).split(path.sep).join("/");
}

function usage() {
  console.log(`Usage: node build-docs.mjs [options] <spec.yaml...>

Builds one self-contained HTML page per OpenAPI spec with @redocly/cli,
plus <out-dir>/index.html linking them.

Options:
  -o, --out-dir <dir>   Output directory (default: docs)
  -t, --title <text>    Site title (default: "API Reference")
  -h, --help            Show this help`);
}

function parseArgs(argv) {
  const opts = { inputs: [], outDir: "docs", title: "API Reference", help: false };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === "-o" || arg === "--out-dir") {
      const value = argv[++i];
      if (!value) fail(`missing value for ${arg}`);
      opts.outDir = value;
    } else if (arg === "-t" || arg === "--title") {
      const value = argv[++i];
      if (!value) fail(`missing value for ${arg}`);
      opts.title = value;
    } else if (arg === "-h" || arg === "--help") {
      opts.help = true;
    } else if (arg.startsWith("-") && arg !== "-") {
      fail(`unknown option ${arg} (try --help)`);
    } else {
      opts.inputs.push(arg);
    }
  }
  return opts;
}

/** Label + sort key derived from the file path, not from info.title. */
function describeSpec(file) {
  const abs = path.resolve(file);
  const rel = relFromCwd(abs);
  const base = path.basename(abs).toLowerCase();
  const parts = rel.split("/");

  let kind = null;
  if (/\.public\.ya?ml$/.test(base) || /\.public\.json$/.test(base)) kind = "public";
  else if (/^openapi\.ya?ml$/.test(base) || /^openapi\.json$/.test(base)) kind = "internal";

  let service = "";
  const at = parts.indexOf("services");
  if (at >= 0 && parts[at + 2] === "contracts" && parts.length === at + 4) {
    service = parts[at + 1];
  } else if (path.basename(path.dirname(abs)) === "contracts") {
    service = path.basename(path.dirname(path.dirname(abs)));
  } else {
    service = path.basename(path.dirname(abs));
    if (!service || service === ".") service = path.basename(abs).replace(/\.(ya?ml|json)$/i, "");
  }

  return {
    file: abs,
    rel,
    label: kind ? `${service} · ${kind}` : service,
    service,
    kindRank: kind === "internal" ? 0 : kind === "public" ? 1 : 2,
  };
}

const BASE_CSS = `
:root { --bg:#fff; --bg-soft:#f5f7f9; --card:#fff; --border:#e2e6eb; --text:#1b1f24; --muted:#5c6673; --accent:#0f766e; --code:#f1f4f6; }
@media (prefers-color-scheme: dark) { :root { --bg:#0f1216; --bg-soft:#131920; --card:#161d24; --border:#242d37; --text:#e5e9ee; --muted:#9aa5b1; --accent:#4fd1c5; --code:#1d242c; } }
* { box-sizing: border-box; }
body { margin:0; background:var(--bg); color:var(--text); font:15px/1.55 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif; }
code, pre { font-family: ui-monospace,SFMono-Regular,Menlo,Consolas,monospace; }
a { color: var(--accent); text-decoration: none; }
a:hover { text-decoration: underline; }
.wrap { max-width: 960px; margin: 0 auto; padding: 2.5rem 1.25rem 4rem; }
h1 { font-size: 1.7rem; margin: 0 0 .35rem; }
h2 { font-size: 1.05rem; margin: 2rem 0 .75rem; text-transform: uppercase; letter-spacing: .07em; color: var(--muted); }
p { margin: .25rem 0; }
.muted { color: var(--muted); }
.grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(17rem, 1fr)); gap: .75rem; }
.card { display: flex; flex-direction: column; gap: .2rem; padding: .85rem 1rem; background: var(--card); border: 1px solid var(--border); border-radius: 10px; color: var(--text); }
.card:hover { border-color: var(--accent); text-decoration: none; }
.card-title { font-weight: 650; }
.card-path { font-family: ui-monospace,SFMono-Regular,Menlo,Consolas,monospace; font-size: .78rem; color: var(--muted); word-break: break-all; }
.topbar { border-bottom: 1px solid var(--border); background: var(--bg-soft); }
.topbar .wrap { padding: .7rem 1.25rem; }
.footer { margin-top: 3rem; padding-top: 1rem; border-top: 1px solid var(--border); color: var(--muted); font-size: .8rem; }
`;

function page({ title, body, backLink = true }) {
  return `<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>${esc(title)}</title>
<style>${BASE_CSS}</style>
</head>
<body>
${backLink ? `<div class="topbar"><div class="wrap"><a href="index.html">← All API documentation</a></div></div>` : ""}
${body}
</body>
</html>
`;
}

function indexPage({ title, apis, generatedAt }) {
  const cards = apis
    .map(
      (api) => `<a class="card" href="${esc(api.href)}">
        <span class="card-title">${esc(api.label)}</span>
        <span class="card-path">${esc(api.rel)}</span>
      </a>`,
    )
    .join("\n      ");

  return page({
    title,
    backLink: false,
    body: `<div class="wrap">
  <h1>${esc(title)}</h1>
  <p class="muted">${apis.length} API specification${apis.length === 1 ? "" : "s"} · generated ${esc(generatedAt)}</p>
  <h2>API reference</h2>
  <div class="grid">
      ${cards}
  </div>
  <p class="footer">Generated by <code>tools/docs/build-docs.mjs</code> using the official Redocly CLI.
  Rebuild with <code>make docs-build</code>, serve with <code>make docs</code>.</p>
</div>`,
  });
}

// --- shared navigation injected into every generated page --------------------

const NAV_HEIGHT = 44;

const NAV_CSS = `
.docs-nav{box-sizing:border-box;position:fixed;inset:0 0 auto 0;z-index:1000;display:flex;align-items:center;gap:.15rem;height:${NAV_HEIGHT}px;padding:0 .5rem;overflow-x:auto;overflow-y:hidden;white-space:nowrap;background:var(--nav-bg,#fff);border-bottom:1px solid var(--nav-border,#e2e6eb);font:13px/1.4 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,"Helvetica Neue",Arial,sans-serif;scrollbar-width:none}
.docs-nav::-webkit-scrollbar{display:none}
.docs-nav a{display:inline-flex;align-items:center;height:100%;padding:0 .6rem;flex:0 0 auto;color:var(--nav-fg,#4b5563);text-decoration:none;border-bottom:2px solid transparent}
.docs-nav a:hover{color:var(--nav-fg-strong,#0f766e);background:var(--nav-hover,#f1f5f8)}
.docs-nav a[aria-current="page"]{color:var(--nav-fg-strong,#0f766e);border-bottom-color:var(--nav-fg-strong,#0f766e);font-weight:650}
.docs-nav .docs-brand{font-weight:700;color:var(--nav-fg-strong,#0f766e)}
body{padding-top:${NAV_HEIGHT}px}
body:has(.redoc.dark) .docs-nav{--nav-bg:#141a21;--nav-border:#28323d;--nav-fg:#9aa5b1;--nav-hover:#1d2731;--nav-fg-strong:#4fd1c5}
@media (prefers-color-scheme:dark){body:not(:has(.redoc.light)) .docs-nav{--nav-bg:#141a21;--nav-border:#28323d;--nav-fg:#9aa5b1;--nav-hover:#1d2731;--nav-fg-strong:#4fd1c5}}
`;

function navHtml(links, currentHref) {
  const items = links
    .map(
      (link) =>
        `<a href="${esc(link.href)}"${link.href === currentHref ? ' aria-current="page"' : ""}>${esc(
          link.label,
        )}</a>`,
    )
    .join("\n  ");
  return `<nav class="docs-nav" aria-label="API documentation">
  <a class="docs-brand" href="index.html">API docs</a>
  ${items}
</nav>`;
}

/** Put the shared nav above Redoc and tell Redoc how tall it is. */
function injectNav(html, links, currentHref) {
  let out = html.replace(/<\/head>/i, () => `<style>${NAV_CSS}</style>\n</head>`);
  out = out.replace(/<body([^>]*)>/i, (_match, attrs) => `<body${attrs}>\n${navHtml(links, currentHref)}`);
  return out;
}

function main() {
  const opts = parseArgs(process.argv.slice(2));
  if (opts.help) {
    usage();
    return;
  }
  if (opts.inputs.length === 0) {
    usage();
    fail("no input files given");
  }

  for (const input of opts.inputs) {
    if (!existsSync(input)) fail(`input not found: ${input}`);
    if (statSync(input).isDirectory()) fail(`input is a directory, not a file: ${input}`);
  }

  const npxCheck = spawnSync(NPX, ["--version"], { encoding: "utf8" });
  if (npxCheck.error || npxCheck.status !== 0) {
    fail(`npx not found (${npxCheck.error ? npxCheck.error.message : "non-zero exit"}); install Node.js 18+`);
  }

  const outDir = path.resolve(opts.outDir);
  mkdirSync(outDir, { recursive: true });

  // Remove pages from a previous build so deleted specs do not linger.
  for (const name of readdirSync(outDir)) {
    if (/^(api|db)-.*\.html$/.test(name)) unlinkSync(path.join(outDir, name));
  }

  const specs = [];
  const seen = new Set();
  for (const input of opts.inputs) {
    const abs = path.resolve(input);
    if (seen.has(abs)) continue;
    seen.add(abs);
    if (/\.(dbml|dblm)$/i.test(abs)) {
      console.warn(`build-docs: skipping ${relFromCwd(abs)} (database schemas are no longer documented)`);
      continue;
    }
    specs.push(describeSpec(abs));
  }

  if (specs.length === 0) fail("nothing to document: no OpenAPI specs given");

  specs.sort(
    (a, b) => a.service.localeCompare(b.service) || a.kindRank - b.kindRank || a.rel.localeCompare(b.rel),
  );

  const usedNames = new Set();
  const uniqueName = (wanted) => {
    let name = wanted;
    let n = 2;
    while (usedNames.has(name)) name = `${wanted}-${n++}`;
    usedNames.add(name);
    return name;
  };

  // Name every page first: the nav on each page links to all of them.
  const apis = specs.map((spec) => ({
    ...spec,
    href: `${uniqueName(`api-${slug(spec.label)}`)}.html`,
  }));
  const links = apis.map((api) => ({ href: api.href, label: api.label }));

  for (const api of apis) {
    const outFile = path.join(outDir, api.href);
    const pageTitle = `${api.label} — ${opts.title}`;

    process.stdout.write(`  api  ${api.label} … `);
    const result = spawnSync(
      NPX,
      [
        "--yes",
        "--package",
        REDOCLY,
        "redocly",
        "build-docs",
        api.file,
        "-o",
        outFile,
        "--title",
        pageTitle,
        "--inlineBundle",
        "--openapi.scrollYOffset",
        String(NAV_HEIGHT),
      ],
      { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"], maxBuffer: 128 * 1024 * 1024 },
    );

    if (result.error) fail(`could not run npx (${result.error.message}); is Node.js installed?`);
    if (result.status !== 0) {
      const output = `${result.stdout || ""}\n${result.stderr || ""}`.trim();
      if (output) console.error(output.split("\n").slice(-40).join("\n"));
      fail(`building ${api.rel} failed (exit ${result.status})`);
    }

    writeFileSync(outFile, injectNav(readFileSync(outFile, "utf8"), links, api.href), "utf8");
    process.stdout.write("ok\n");
  }

  const generatedAt = new Date().toISOString().slice(0, 10);
  writeFileSync(
    path.join(outDir, "index.html"),
    injectNav(indexPage({ title: opts.title, apis, generatedAt }), links, "index.html"),
    "utf8",
  );

  console.log(
    `build-docs: ${apis.length} API page${apis.length === 1 ? "" : "s"} -> ${relFromCwd(outDir)}/index.html`,
  );
}

main();
