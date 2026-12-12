(() => {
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
