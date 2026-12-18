// Drives a Chrome of its own (empty profile, headless) through the demo.
// Usage: node drive.mjs <script.mjs>. The script gets a page with helpers.
import { spawn } from "node:child_process";
import { mkdtempSync, writeFileSync, existsSync, readFileSync } from "node:fs";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";

const here = import.meta.dirname, out = process.env.OUT ?? here;
const profile = mkdtempSync(join(here, "profile-"));
const chrome = spawn(process.env.BROWSER ?? "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", [
  "--headless=new", "--remote-debugging-port=0", `--user-data-dir=${profile}`, "--no-first-run", "--no-default-browser-check",
  "--disable-background-networking", "--disable-component-update", "--disable-sync", "--hide-scrollbars=false", "--window-size=1240,780", "about:blank",
], { stdio: "ignore" });
const wait = (ms) => new Promise((r) => setTimeout(r, ms));
let port;
for (let i = 0; i < 100 && !port; i++) {
  await wait(100);
  const f = join(profile, "DevToolsActivePort");
  if (existsSync(f)) port = readFileSync(f, "utf8").split("\n")[0];
}
try {
  const [target] = (await (await fetch(`http://127.0.0.1:${port}/json`)).json()).filter((t) => t.type === "page");
  const ws = new WebSocket(target.webSocketDebuggerUrl);
  await new Promise((r) => (ws.onopen = r));
  let n = 0;
  const open = new Map(), log = [];
  ws.onmessage = (m) => {
    const d = JSON.parse(m.data);
    if (d.id) (d.error ? open.get(d.id)[1](new Error(d.error.message)) : open.get(d.id)[0](d.result));
    else if (d.method === "Runtime.exceptionThrown") log.push("EXCEPTION " + (d.params.exceptionDetails.exception?.description ?? d.params.exceptionDetails.text));
    else if (d.method === "Runtime.consoleAPICalled") log.push(`${d.params.type}: ${d.params.args.map((a) => a.value ?? a.description).join(" ")}`);
    else if (d.method === "Log.entryAdded") log.push(`${d.params.entry.level}: ${d.params.entry.text} ${d.params.entry.url ?? ""}`);
  };
  const send = (method, params = {}) => new Promise((ok, no) => { open.set(++n, [ok, no]); ws.send(JSON.stringify({ id: n, method, params })); });
  await Promise.all([send("Page.enable"), send("Runtime.enable"), send("Log.enable")]);
  const js = async (expression) => {
    const r = await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true, userGesture: true });
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description ?? r.exceptionDetails.text);
    return r.result.value;
  };
  const page = {
    wait, send, js, log,
    goto: async (url = process.env.DEMO ?? "http://127.0.0.1:8080/") => { await send("Page.navigate", { url }); await wait(300); },
    size: (width, height, scale = 2) => send("Emulation.setDeviceMetricsOverride", { width, height, deviceScaleFactor: scale, mobile: false }),
    scheme: (value) => send("Emulation.setEmulatedMedia", { features: [{ name: "prefers-color-scheme", value }] }),
    until: async (expression, ms = 10000) => {
      for (const end = Date.now() + ms; Date.now() < end; await wait(50)) if (await js(expression)) return true;
      throw new Error("never true: " + expression);
    },
    // the visible element with this role-ish selector and text
    at: (selector, text) => js(`(() => { const e = [...document.querySelectorAll(${JSON.stringify(selector)})].find((e) => e.checkVisibility() && (${JSON.stringify(text ?? null)} === null || (e.ariaLabel ?? "") === ${JSON.stringify(text ?? "")} || e.textContent.trim() === ${JSON.stringify(text ?? "")})); if (!e) return null; e.scrollIntoView({ block: "nearest" }); const r = e.getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`),
    move: (x, y) => send("Input.dispatchMouseEvent", { type: "mouseMoved", x, y }),
    click: async (selector, text, options = {}) => {
      let p = await page.at(selector, text);
      for (let i = 0; i < 60 && (!p || await js(`document.elementFromPoint(${p[0]}, ${p[1]})?.closest("button")?.ariaDisabled === "true"`)); i++) { await wait(50); p = await page.at(selector, text); } // works by now
      if (!p) throw new Error(`nothing to click: ${selector} ${text ?? ""}`);
      await page.move(...p);
      for (const type of ["mousePressed", "mouseReleased"]) await send("Input.dispatchMouseEvent", { type, x: p[0], y: p[1], button: "left", clickCount: 1, ...options });
      await wait(60);
    },
    key: async (key, modifiers = 0, code) => {
      const vk = { Enter: 13, Escape: 27, ArrowDown: 40, ArrowUp: 38, Tab: 9, End: 35, Home: 36, PageDown: 34, F5: 116 }[key] ?? key.toUpperCase().charCodeAt(0);
      const text = key === "Enter" ? "\r" : key.length === 1 && !(modifiers & 6) ? key : undefined;
      await send("Input.dispatchKeyEvent", { type: text ? "keyDown" : "rawKeyDown", key, code: code ?? key, windowsVirtualKeyCode: vk, modifiers, text });
      await send("Input.dispatchKeyEvent", { type: "keyUp", key, code: code ?? key, windowsVirtualKeyCode: vk, modifiers });
      await wait(20);
    },
    type: async (text) => { for (const c of text) { await send("Input.insertText", { text: c }); await wait(15); } },
    shot: async (name) => {
      const { data } = await send("Page.captureScreenshot", { format: "png" });
      writeFileSync(join(out, `${name}.png`), Buffer.from(data, "base64"));
      console.log("shot", name);
    },
  };
  await (await import(pathToFileURL(resolve(process.argv[2])))).default(page);
  if (log.length) console.log("CONSOLE:\n" + log.join("\n"));
} finally {
  chrome.kill();
}
