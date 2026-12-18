// Headless screenshots for proof/: Grafana panels, terminal-style renders of CLI logs, and the CI run page.
// Usage: node shots.mjs <out-dir> <spec-json>   spec: [{name, url?, text?, title?, wait?, selector?}]
import { chromium } from "@playwright/test";
import { readFileSync } from "node:fs";

const [outDir, specFile] = process.argv.slice(2);
const specs = JSON.parse(readFileSync(specFile, "utf8"));
const esc = (s) => s.replace(/[&<>]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;" })[c]);

const browser = await chromium.launch();
const page = await browser.newPage({ viewport: { width: 1600, height: 1000 }, colorScheme: "dark" });
for (const s of specs) {
  if (s.text) {
    const body = esc(readFileSync(s.text, "utf8"))
      .replace(/(PASS|identical on nodes[^\n]*|status true|↓[^\n]*)/g, '<span class="ok">$1</span>')
      .replace(/(FAIL|MISMATCH)/g, '<span class="bad">$1</span>');
    await page.setContent(`<html><body style="margin:0;background:#0d1117;color:#c9d1d9;font:14px/1.45 Consolas,'DejaVu Sans Mono',monospace">
      <div style="padding:14px 20px;background:#161b22;border-bottom:1px solid #30363d;color:#8b949e">${esc(s.title || s.name)}</div>
      <pre style="margin:0;padding:18px 20px;white-space:pre-wrap">${body}</pre>
      <style>.ok{color:#3fb950}.bad{color:#f85149}</style></body></html>`);
    await page.screenshot({ path: `${outDir}/${s.name}.png`, fullPage: true });
  } else {
    await page.goto(s.url, { waitUntil: "networkidle", timeout: 60000 });
    await page.waitForTimeout(s.wait ?? 4000);
    await page.screenshot({ path: `${outDir}/${s.name}.png`, fullPage: !s.viewportOnly });
  }
  console.log(`screenshot ${s.name}.png`);
}
await browser.close();
