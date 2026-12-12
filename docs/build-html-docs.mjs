import fs from "node:fs";
import path from "node:path";

const DOCS_DIR = path.resolve("d:/AppFabric/docs");
const IAM_DIR = path.join(DOCS_DIR, "iam");
const SITE_DIR = path.join(DOCS_DIR, "site");
const SITE_IAM_DIR = path.join(SITE_DIR, "iam");
const SITE_URL = process.env.DOCS_BASE_URL || "https://docs.appfabric.dev";

const PAGES = [
  { slug: "index", src: path.join(DOCS_DIR, "README.md"), out: "index.html", navTitle: "IAM Overview", section: "Getting Started", order: 0 },
  { slug: "quickstart", src: path.join(IAM_DIR, "quickstart.md"), out: "iam/quickstart.html", navTitle: "1. Quickstart (5 min)", section: "Core Adoption", order: 1 },
  { slug: "users-and-profiles", src: path.join(IAM_DIR, "users-and-profiles.md"), out: "iam/users-and-profiles.html", navTitle: "2. Users & Profiles", section: "Core Adoption", order: 2 },
  { slug: "authentication-and-mfa", src: path.join(IAM_DIR, "authentication-and-mfa.md"), out: "iam/authentication-and-mfa.html", navTitle: "3. Auth & MFA", section: "Security", order: 3 },
  { slug: "social-and-enterprise-sso", src: path.join(IAM_DIR, "social-and-enterprise-sso.md"), out: "iam/social-and-enterprise-sso.html", navTitle: "4. Social & Enterprise SSO", section: "Federation", order: 4 },
  { slug: "apps-and-m2m-clients", src: path.join(IAM_DIR, "apps-and-m2m-clients.md"), out: "iam/apps-and-m2m-clients.html", navTitle: "5. Apps & M2M Clients", section: "Integration", order: 5 },
  { slug: "roles-and-rbac", src: path.join(IAM_DIR, "roles-and-rbac.md"), out: "iam/roles-and-rbac.html", navTitle: "6. Roles & RBAC", section: "Access Control", order: 6 },
  { slug: "tokens-and-sessions", src: path.join(IAM_DIR, "tokens-and-sessions.md"), out: "iam/tokens-and-sessions.html", navTitle: "7. Tokens & Sessions", section: "Security", order: 7 },
  { slug: "multi-tenancy-and-sso", src: path.join(IAM_DIR, "multi-tenancy-and-sso.md"), out: "iam/multi-tenancy-and-sso.html", navTitle: "8. Multi-Tenancy & Modes", section: "Architecture", order: 8 },
  { slug: "audit-events-and-quotas", src: path.join(IAM_DIR, "audit-events-and-quotas.md"), out: "iam/audit-events-and-quotas.html", navTitle: "9. Audit Events & Quotas", section: "Operations", order: 9 },
];

function escapeHtml(str) {
  return str
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

function slugify(text) {
  return text
    .toLowerCase()
    .replace(/<[^>]+>/g, "")
    .replace(/[^a-z0-9\s-]/g, "")
    .trim()
    .replace(/\s+/g, "-");
}

function inlineMd(text, isIndex) {
  let s = escapeHtml(text);
  // Images ![alt](url)
  s = s.replace(/!\[([^\]]*)\]\(([^)]+)\)/g, (_, alt, url) => {
    const fixedUrl = isIndex ? url.replace(/^\.\//, "iam/") : url;
    return `<figure class="doc-figure"><img src="${fixedUrl}" alt="${alt}" loading="lazy" /><figcaption>${alt}</figcaption></figure>`;
  });
  // Links [label](url)
  s = s.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, label, url) => {
    let href = url;
    if (href.endsWith(".md")) {
      href = href.replace(/\.md$/, ".html");
      if (isIndex && !href.startsWith("iam/") && !href.startsWith("http")) {
        href = `iam/${href}`;
      }
    }
    return `<a href="${href}">${label}</a>`;
  });
  // Bold **text**
  s = s.replace(/\*\*([^*]+)\*\*/g, "<strong>$1</strong>");
  // Inline code `code`
  s = s.replace(/`([^`]+)`/g, "<code>$1</code>");
  return s;
}

function parseMarkdown(md, isIndex) {
  const lines = md.replace(/\r\n/g, "\n").split("\n");
  const html = [];
  const headings = [];
  let title = "AppFabric IAM Documentation";
  let description = "";
  const tryItOutSteps = [];
  const faqItems = [];
  let currentSection = "";

  let i = 0;
  while (i < lines.length) {
    const line = lines[i];

    // Fenced code block
    if (line.startsWith("```")) {
      const lang = line.slice(3).trim();
      const codeLines = [];
      i++;
      while (i < lines.length && !lines[i].startsWith("```")) {
        codeLines.push(lines[i]);
        i++;
      }
      i++;
      const code = codeLines.join("\n");
      if (lang === "mermaid") {
        html.push(`<div class="mermaid-card"><pre class="mermaid">${escapeHtml(code)}</pre></div>`);
      } else {
        html.push(
          `<div class="code-block"><div class="code-header"><span>${escapeHtml(lang || "text")}</span><button type="button" class="copy-btn" aria-label="Copy code">Copy</button></div><pre><code class="language-${escapeHtml(lang || "text")}">${escapeHtml(code)}</code></pre></div>`
        );
      }
      continue;
    }

    // Horizontal rule
    if (/^---+$/.test(line.trim())) {
      html.push("<hr />");
      i++;
      continue;
    }

    // Headings
    const hMatch = line.match(/^(#{1,3})\s+(.+)$/);
    if (hMatch) {
      const level = hMatch[1].length;
      const rawText = hMatch[2].trim();
      const id = slugify(rawText);
      if (level === 1) {
        title = rawText.replace(/\*\*/g, "");
      } else {
        headings.push({ level, text: rawText.replace(/`/g, ""), id });
        currentSection = rawText.toLowerCase();
      }
      html.push(`<h${level} id="${id}">${inlineMd(rawText, isIndex)}</h${level}>`);
      i++;
      continue;
    }

    // Table
    if (line.trim().startsWith("|") && i + 1 < lines.length && /^\s*\|[-:\s|]+\|\s*$/.test(lines[i + 1])) {
      const parseRow = (r) =>
        r
          .trim()
          .replace(/^\|/, "")
          .replace(/\|$/, "")
          .split("|")
          .map((c) => c.trim());
      const headers = parseRow(line);
      i += 2;
      const rows = [];
      while (i < lines.length && lines[i].trim().startsWith("|")) {
        rows.push(parseRow(lines[i]));
        i++;
      }
      if (currentSection.includes("troubleshooting") && rows.length > 0) {
        for (const r of rows) {
          if (r.length >= 3) {
            faqItems.push({ q: r[0].replace(/[`*]/g, ""), a: `${r[1]} Fix: ${r[2]}`.replace(/[`*]/g, "") });
          }
        }
      }
      html.push('<div class="table-wrap"><table><thead><tr>');
      for (const h of headers) html.push(`<th>${inlineMd(h, isIndex)}</th>`);
      html.push("</tr></thead><tbody>");
      for (const r of rows) {
        html.push("<tr>");
        for (const c of r) html.push(`<td>${inlineMd(c, isIndex)}</td>`);
        html.push("</tr>");
      }
      html.push("</tbody></table></div>");
      continue;
    }

    // Blockquote
    if (line.trim().startsWith(">")) {
      const quoteLines = [];
      while (i < lines.length && lines[i].trim().startsWith(">")) {
        quoteLines.push(lines[i].replace(/^>\s?/, ""));
        i++;
      }
      html.push(`<blockquote>${quoteLines.map((q) => inlineMd(q, isIndex)).join("<br />")}</blockquote>`);
      continue;
    }

    // Unordered list
    if (/^\s*[-*]\s+/.test(line)) {
      html.push("<ul>");
      while (i < lines.length && /^\s*[-*]\s+/.test(lines[i])) {
        const item = lines[i].replace(/^\s*[-*]\s+/, "");
        html.push(`<li>${inlineMd(item, isIndex)}</li>`);
        i++;
      }
      html.push("</ul>");
      continue;
    }

    // Ordered list
    if (/^\s*\d+\.\s+/.test(line)) {
      html.push("<ol>");
      while (i < lines.length && /^\s*\d+\.\s+/.test(lines[i])) {
        const item = lines[i].replace(/^\s*\d+\.\s+/, "");
        if (currentSection.includes("try it out")) {
          tryItOutSteps.push(item.replace(/[`*]/g, ""));
        }
        html.push(`<li>${inlineMd(item, isIndex)}</li>`);
        i++;
      }
      html.push("</ol>");
      continue;
    }

    // Blank line
    if (line.trim() === "") {
      i++;
      continue;
    }

    // Paragraph (gather contiguous non-special lines)
    const para = [];
    while (
      i < lines.length &&
      lines[i].trim() !== "" &&
      !lines[i].startsWith("#") &&
      !lines[i].startsWith("```") &&
      !lines[i].trim().startsWith(">") &&
      !lines[i].trim().startsWith("|") &&
      !/^---+$/.test(lines[i].trim()) &&
      !/^\s*[-*]\s+/.test(lines[i]) &&
      !/^\s*\d+\.\s+/.test(lines[i])
    ) {
      para.push(lines[i].trim());
      i++;
    }
    const text = para.join(" ");
    if (!description && !text.startsWith("![")) {
      description = text.replace(/[`*[\]()]/g, "").slice(0, 160);
    }
    html.push(`<p>${inlineMd(text, isIndex)}</p>`);
  }

  return { title, description, headings, tryItOutSteps, faqItems, bodyHtml: html.join("\n") };
}

function buildJsonLd(page, parsed) {
  const url = `${SITE_URL}/${page.out === "index.html" ? "" : page.out}`;
  const graph = [
    {
      "@type": "TechArticle",
      headline: parsed.title,
      description: parsed.description,
      url,
      author: { "@type": "Organization", name: "AppFabric" },
      publisher: { "@type": "Organization", name: "AppFabric" },
      proficiencyLevel: "Beginner to Intermediate",
    },
    {
      "@type": "BreadcrumbList",
      itemListElement: [
        { "@type": "ListItem", position: 1, name: "AppFabric Docs", item: `${SITE_URL}/` },
        ...(page.out !== "index.html"
          ? [{ "@type": "ListItem", position: 2, name: page.navTitle, item: url }]
          : []),
      ],
    },
  ];
  if (parsed.tryItOutSteps.length > 0) {
    graph.push({
      "@type": "HowTo",
      name: `${parsed.title} — Try It Out`,
      step: parsed.tryItOutSteps.map((s, idx) => ({
        "@type": "HowToStep",
        position: idx + 1,
        text: s,
      })),
    });
  }
  if (parsed.faqItems.length > 0) {
    graph.push({
      "@type": "FAQPage",
      mainEntity: parsed.faqItems.map((f) => ({
        "@type": "Question",
        name: f.q,
        acceptedAnswer: { "@type": "Answer", text: f.a },
      })),
    });
  }
  return JSON.stringify({ "@context": "https://schema.org", "@graph": graph });
}

function copyDir(src, dest) {
  if (!fs.existsSync(src)) return;
  fs.mkdirSync(dest, { recursive: true });
  for (const entry of fs.readdirSync(src, { withFileTypes: true })) {
    const s = path.join(src, entry.name);
    const d = path.join(dest, entry.name);
    if (entry.isDirectory()) copyDir(s, d);
    else fs.copyFileSync(s, d);
  }
}

fs.rmSync(SITE_DIR, { recursive: true, force: true });
fs.mkdirSync(SITE_IAM_DIR, { recursive: true });
copyDir(path.join(IAM_DIR, "assets"), path.join(SITE_IAM_DIR, "assets"));

const CSS = `:root {
  --bg: #ffffff;
  --bg-subtle: #f8fafc;
  --bg-elevated: #ffffff;
  --text: #0f172a;
  --text-muted: #475569;
  --border: #e2e8f0;
  --accent: #4f46e5;
  --accent-hover: #4338ca;
  --accent-soft: #eef2ff;
  --code-bg: #0f172a;
  --code-text: #f8fafc;
  --radius: 0.75rem;
  --font-sans: "Inter", -apple-system, BlinkMacSystemFont, "Segoe UI", Roboto, sans-serif;
  --font-mono: "JetBrains Mono", ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
}
html[data-theme="dark"] {
  --bg: #020617;
  --bg-subtle: #0f172a;
  --bg-elevated: #0f172a;
  --text: #f8fafc;
  --text-muted: #94a3b8;
  --border: #1e293b;
  --accent: #818cf8;
  --accent-hover: #a5b4fc;
  --accent-soft: rgba(99, 102, 241, 0.14);
  --code-bg: #0b1120;
  --code-text: #e2e8f0;
}
* { box-sizing: border-box; }
html { font-size: 16px; scroll-behavior: smooth; }
body {
  margin: 0;
  font-family: var(--font-sans);
  background: var(--bg);
  color: var(--text);
  line-height: 1.65;
  -webkit-font-smoothing: antialiased;
}
:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; border-radius: 4px; }
.skip-link {
  position: absolute; left: -9999px; top: 0.5rem; z-index: 100;
  background: var(--accent); color: #fff; padding: 0.5rem 0.875rem; border-radius: 0.5rem;
}
.skip-link:focus { left: 0.75rem; }
.topbar {
  position: sticky; top: 0; z-index: 40; height: 3.5rem;
  display: flex; align-items: center; justify-content: space-between; gap: 1rem;
  padding: 0 1.25rem;
  background: color-mix(in srgb, var(--bg) 88%, transparent);
  backdrop-filter: blur(10px);
  border-bottom: 1px solid var(--border);
}
.brand { display: flex; align-items: center; gap: 0.625rem; text-decoration: none; color: var(--text); font-weight: 700; font-size: 0.95rem; }
.brand-mark {
  display: inline-grid; place-items: center; width: 1.85rem; height: 1.85rem;
  border-radius: 0.5rem; background: var(--accent); color: #fff; font-size: 0.8rem; font-weight: 700;
}
.topbar-actions { display: flex; align-items: center; gap: 0.625rem; }
.search-input {
  min-height: 2.125rem; padding: 0.35rem 0.75rem; border-radius: 0.5rem;
  border: 1px solid var(--border); background: var(--bg-subtle); color: var(--text);
  font-size: 0.875rem; width: 14rem;
}
.theme-btn, .menu-btn {
  min-height: 2.125rem; padding: 0.35rem 0.75rem; border-radius: 0.5rem;
  border: 1px solid var(--border); background: var(--bg-elevated); color: var(--text);
  font-size: 0.8125rem; font-weight: 500; cursor: pointer;
}
.theme-btn:hover, .menu-btn:hover { background: var(--bg-subtle); }
.menu-btn { display: none; }
.shell {
  max-width: 88rem; margin: 0 auto;
  display: grid; grid-template-columns: 16.5rem minmax(0, 1fr) 14rem; gap: 2rem;
  padding: 1.5rem 1.25rem 4rem;
}
.sidebar {
  position: sticky; top: 5rem; align-self: start;
  max-height: calc(100dvh - 6rem); overflow-y: auto; padding-right: 0.5rem;
}
.nav-group { margin-bottom: 1.25rem; }
.nav-label {
  font-size: 0.7rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.08em;
  color: var(--text-muted); margin: 0 0 0.4rem 0.625rem;
}
.nav-list { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.15rem; }
.nav-link {
  display: block; padding: 0.4rem 0.625rem; border-radius: 0.5rem;
  text-decoration: none; font-size: 0.875rem; color: var(--text-muted);
  border-left: 2px solid transparent;
}
.nav-link:hover { color: var(--text); background: var(--bg-subtle); }
.nav-link[aria-current="page"] {
  color: var(--accent); background: var(--accent-soft);
  border-left-color: var(--accent); font-weight: 600;
}
.content { min-width: 0; max-width: 72ch; }
.breadcrumbs {
  display: flex; align-items: center; gap: 0.4rem; list-style: none; padding: 0; margin: 0 0 1rem;
  font-size: 0.8125rem; color: var(--text-muted);
}
.breadcrumbs a { color: var(--text-muted); text-decoration: none; }
.breadcrumbs a:hover { color: var(--text); }
article h1 {
  font-size: clamp(1.75rem, 1.4rem + 1.2vw, 2.25rem);
  line-height: 1.2; letter-spacing: -0.025em; margin: 0 0 0.75rem; text-wrap: balance;
}
article h2 {
  font-size: 1.375rem; line-height: 1.3; letter-spacing: -0.015em;
  margin: 2.25rem 0 0.75rem; padding-top: 1.25rem; border-top: 1px solid var(--border);
  text-wrap: balance;
}
article h3 { font-size: 1.075rem; line-height: 1.4; margin: 1.5rem 0 0.5rem; }
article p { margin: 0 0 1rem; color: var(--text); }
article ul, article ol { margin: 0 0 1rem; padding-left: 1.4rem; }
article li { margin-bottom: 0.35rem; }
article a { color: var(--accent); text-decoration: underline; text-underline-offset: 2px; }
article code {
  font-family: var(--font-mono); font-size: 0.85em;
  background: var(--bg-subtle); border: 1px solid var(--border);
  padding: 0.1rem 0.35rem; border-radius: 0.35rem;
}
.code-block {
  margin: 1rem 0 1.25rem; border-radius: var(--radius); overflow: hidden;
  border: 1px solid var(--border); background: var(--code-bg);
}
.code-header {
  display: flex; justify-content: space-between; align-items: center;
  padding: 0.45rem 0.875rem; background: rgba(255,255,255,0.04);
  border-bottom: 1px solid rgba(255,255,255,0.08);
  font-family: var(--font-mono); font-size: 0.75rem; color: #94a3b8;
}
.copy-btn {
  background: rgba(255,255,255,0.08); color: #e2e8f0; border: 1px solid rgba(255,255,255,0.12);
  border-radius: 0.35rem; padding: 0.2rem 0.5rem; font-size: 0.7rem; cursor: pointer;
}
.code-block pre { margin: 0; padding: 0.9rem 1rem; overflow-x: auto; color: var(--code-text); font-family: var(--font-mono); font-size: 0.84rem; line-height: 1.55; }
.code-block pre code { background: none; border: none; padding: 0; color: inherit; }
.mermaid-card {
  margin: 1.25rem 0; padding: 1.25rem; border-radius: var(--radius);
  border: 1px solid var(--border); background: var(--bg-subtle); overflow-x: auto;
}
.table-wrap { margin: 1rem 0 1.5rem; overflow-x: auto; border: 1px solid var(--border); border-radius: var(--radius); }
table { width: 100%; border-collapse: collapse; font-size: 0.875rem; text-align: left; }
th { background: var(--bg-subtle); font-weight: 600; padding: 0.65rem 0.85rem; border-bottom: 1px solid var(--border); }
td { padding: 0.65rem 0.85rem; border-bottom: 1px solid var(--border); vertical-align: top; }
tr:last-child td { border-bottom: none; }
blockquote {
  margin: 1rem 0; padding: 0.75rem 1rem; border-left: 3px solid var(--accent);
  background: var(--accent-soft); border-radius: 0 0.5rem 0.5rem 0; font-size: 0.92rem;
}
.doc-figure {
  margin: 1rem 0 1.5rem; border: 1px solid var(--border); border-radius: var(--radius);
  overflow: hidden; background: var(--bg-subtle);
}
.doc-figure img { display: block; width: 100%; height: auto; }
.doc-figure figcaption {
  padding: 0.5rem 0.875rem; font-size: 0.78rem; color: var(--text-muted);
  border-top: 1px solid var(--border); text-transform: capitalize;
}
.pager {
  display: flex; justify-content: space-between; gap: 1rem; margin-top: 3rem;
  padding-top: 1.5rem; border-top: 1px solid var(--border);
}
.pager a {
  display: inline-flex; flex-direction: column; gap: 0.15rem; padding: 0.75rem 1rem;
  border: 1px solid var(--border); border-radius: var(--radius); text-decoration: none;
  color: var(--text); font-size: 0.875rem; min-width: 11rem;
}
.pager a:hover { border-color: var(--accent); background: var(--bg-subtle); }
.pager span { font-size: 0.7rem; color: var(--text-muted); text-transform: uppercase; letter-spacing: 0.06em; }
.toc { position: sticky; top: 5rem; align-self: start; font-size: 0.8125rem; }
.toc-title { font-size: 0.7rem; font-weight: 700; text-transform: uppercase; letter-spacing: 0.08em; color: var(--text-muted); margin: 0 0 0.5rem; }
.toc ul { list-style: none; padding: 0; margin: 0; display: grid; gap: 0.3rem; }
.toc a { color: var(--text-muted); text-decoration: none; }
.toc a:hover { color: var(--accent); }
@media (max-width: 1100px) { .shell { grid-template-columns: 15rem minmax(0, 1fr); } .toc { display: none; } }
@media (max-width: 820px) {
  .menu-btn { display: inline-flex; align-items: center; }
  .shell { grid-template-columns: 1fr; }
  .sidebar { display: none; position: fixed; inset: 3.5rem auto 0 0; width: 17rem; background: var(--bg); border-right: 1px solid var(--border); padding: 1rem; z-index: 50; }
  .sidebar.open { display: block; }
  .search-input { width: 9.5rem; }
}
`;

const JS = `(() => {
  const root = document.documentElement;
  const saved = localStorage.getItem("af-docs-theme");
  const prefersDark = window.matchMedia("(prefers-color-scheme: dark)").matches;
  const theme = saved || (prefersDark ? "dark" : "light");
  root.setAttribute("data-theme", theme);

  const btn = document.getElementById("theme-toggle");
  const syncLabel = () => { if (btn) btn.textContent = root.getAttribute("data-theme") === "dark" ? "Light" : "Dark"; };
  syncLabel();
  btn?.addEventListener("click", () => {
    const next = root.getAttribute("data-theme") === "dark" ? "light" : "dark";
    root.setAttribute("data-theme", next);
    localStorage.setItem("af-docs-theme", next);
    syncLabel();
  });

  const menuBtn = document.getElementById("menu-toggle");
  const sidebar = document.getElementById("docs-sidebar");
  menuBtn?.addEventListener("click", () => sidebar?.classList.toggle("open"));

  const search = document.getElementById("docs-search");
  search?.addEventListener("input", () => {
    const q = search.value.trim().toLowerCase();
    document.querySelectorAll(".nav-link").forEach((a) => {
      const match = !q || a.textContent.toLowerCase().includes(q);
      a.parentElement.style.display = match ? "" : "none";
    });
  });

  document.querySelectorAll(".copy-btn").forEach((b) => {
    b.addEventListener("click", async () => {
      const code = b.closest(".code-block")?.querySelector("code")?.textContent || "";
      try {
        await navigator.clipboard.writeText(code);
        b.textContent = "Copied";
        setTimeout(() => (b.textContent = "Copy"), 1500);
      } catch {}
    });
  });
})();
`;

fs.writeFileSync(path.join(SITE_DIR, "styles.css"), CSS, "utf8");
fs.writeFileSync(path.join(SITE_DIR, "app.js"), JS, "utf8");

function buildSidebar(currentOut, depthPrefix) {
  const groups = new Map();
  for (const p of PAGES) {
    if (!groups.has(p.section)) groups.set(p.section, []);
    groups.get(p.section).push(p);
  }
  let out = "";
  for (const [sec, items] of groups.entries()) {
    out += `<div class="nav-group"><p class="nav-label">${escapeHtml(sec)}</p><ul class="nav-list">`;
    for (const item of items) {
      const href = `${depthPrefix}${item.out}`;
      const current = item.out === currentOut ? ' aria-current="page"' : "";
      out += `<li><a class="nav-link" href="${href}"${current}>${escapeHtml(item.navTitle)}</a></li>`;
    }
    out += "</ul></div>";
  }
  return out;
}

const llmsLines = [
  "# AppFabric IAM Documentation",
  "",
  "> Production-ready multi-tenant authentication, MFA, social/enterprise SSO, RBAC, M2M auth, and session security.",
  "",
  "## Guides",
  "",
];
const sitemapUrls = [];

for (let idx = 0; idx < PAGES.length; idx++) {
  const page = PAGES[idx];
  const isIndex = page.out === "index.html";
  const depthPrefix = isIndex ? "" : "../";
  const md = fs.readFileSync(page.src, "utf8");
  const parsed = parseMarkdown(md, isIndex);
  const canonical = `${SITE_URL}/${isIndex ? "" : page.out}`;
  const jsonLd = buildJsonLd(page, parsed);

  const prev = idx > 0 ? PAGES[idx - 1] : null;
  const next = idx < PAGES.length - 1 ? PAGES[idx + 1] : null;

  const tocHtml = parsed.headings
    .filter((h) => h.level === 2)
    .map((h) => `<li><a href="#${h.id}">${escapeHtml(h.text)}</a></li>`)
    .join("");

  const htmlDoc = `<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>${escapeHtml(parsed.title)} | AppFabric IAM Docs</title>
  <meta name="description" content="${escapeHtml(parsed.description)}" />
  <link rel="canonical" href="${canonical}" />
  <meta property="og:type" content="article" />
  <meta property="og:title" content="${escapeHtml(parsed.title)} | AppFabric IAM Docs" />
  <meta property="og:description" content="${escapeHtml(parsed.description)}" />
  <meta property="og:url" content="${canonical}" />
  <meta name="twitter:card" content="summary_large_image" />
  <meta name="twitter:title" content="${escapeHtml(parsed.title)} | AppFabric IAM Docs" />
  <meta name="twitter:description" content="${escapeHtml(parsed.description)}" />
  <link rel="stylesheet" href="${depthPrefix}styles.css" />
  <script type="application/ld+json">${jsonLd}</script>
</head>
<body>
  <a class="skip-link" href="#main-content">Skip to content</a>
  <header class="topbar">
    <div style="display:flex;align-items:center;gap:0.75rem;">
      <button id="menu-toggle" class="menu-btn" type="button" aria-label="Toggle navigation">Menu</button>
      <a class="brand" href="${depthPrefix}index.html">
        <span class="brand-mark" aria-hidden="true">AF</span>
        <span>AppFabric IAM Docs</span>
      </a>
    </div>
    <div class="topbar-actions">
      <input id="docs-search" class="search-input" type="search" placeholder="Filter guides..." aria-label="Filter guides" />
      <button id="theme-toggle" class="theme-btn" type="button" aria-label="Toggle color theme">Dark</button>
    </div>
  </header>

  <div class="shell">
    <aside id="docs-sidebar" class="sidebar" aria-label="Documentation sidebar">
      <nav aria-label="Primary">${buildSidebar(page.out, depthPrefix)}</nav>
    </aside>

    <main id="main-content" class="content">
      <nav aria-label="Breadcrumb">
        <ol class="breadcrumbs">
          <li><a href="${depthPrefix}index.html">AppFabric Docs</a></li>
          ${!isIndex ? `<li aria-hidden="true">/</li><li aria-current="page">${escapeHtml(page.navTitle)}</li>` : ""}
        </ol>
      </nav>
      <article>${parsed.bodyHtml}</article>
      <nav class="pager" aria-label="Pagination">
        ${prev ? `<a href="${depthPrefix}${prev.out}"><span>Previous</span><strong>${escapeHtml(prev.navTitle)}</strong></a>` : "<span></span>"}
        ${next ? `<a href="${depthPrefix}${next.out}" style="text-align:right;"><span>Next</span><strong>${escapeHtml(next.navTitle)}</strong></a>` : "<span></span>"}
      </nav>
    </main>

    <aside class="toc" aria-label="On this page">
      <p class="toc-title">On this page</p>
      <ul>${tocHtml}</ul>
    </aside>
  </div>

  <script src="${depthPrefix}app.js" defer></script>
  <script type="module">
    import mermaid from "https://cdn.jsdelivr.net/npm/mermaid@11/dist/mermaid.esm.min.mjs";
    const isDark = document.documentElement.getAttribute("data-theme") === "dark";
    mermaid.initialize({ startOnLoad: true, theme: isDark ? "dark" : "default" });
  </script>
</body>
</html>`;

  fs.writeFileSync(path.join(SITE_DIR, page.out), htmlDoc, "utf8");
  sitemapUrls.push(canonical);
  llmsLines.push(`- [${parsed.title}](${canonical}): ${parsed.description}`);
}

const sitemap = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${sitemapUrls.map((u) => `  <url><loc>${u}</loc></url>`).join("\n")}
</urlset>
`;
fs.writeFileSync(path.join(SITE_DIR, "sitemap.xml"), sitemap, "utf8");
fs.writeFileSync(
  path.join(SITE_DIR, "robots.txt"),
  `User-agent: *\nAllow: /\nSitemap: ${SITE_URL}/sitemap.xml\n`,
  "utf8"
);
fs.writeFileSync(path.join(SITE_DIR, "llms.txt"), llmsLines.join("\n") + "\n", "utf8");
console.log(`Generated ${PAGES.length} HTML pages, sitemap.xml, robots.txt, and llms.txt in ${SITE_DIR}`);
