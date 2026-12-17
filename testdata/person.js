// What the scripts have in common that use the app's own page like a person.
export const wait = (ms) => new Promise((done) => setTimeout(done, ms));

const load = window.fetch;
/** report tells the test something, or has it do what the page cannot. */
export const report = (text) => load("/report/" + encodeURIComponent(text)).catch(() => {});

for (const event of ["error", "unhandledrejection", "securitypolicyviolation"]) {
  addEventListener(event, (e) => {
    // What Wails says when a call fails that the page has given up before.
    if (e.reason?.name === "CancelledRejectionError" && /context canceled/.test(e.reason.message)) return;
    report(`broken: ${event} ${e.message ?? e.reason ?? e.violatedDirective}`);
  });
}

export const find = async (selector, text) => {
  for (const end = Date.now() + 60_000; Date.now() < end; await wait(50)) {
    const found = [...document.querySelectorAll(selector)].find(
      (e) => e.getClientRects().length && (!text || e.getAttribute("aria-label") === text || e.textContent.trim() === text),
    );
    if (found) return found;
  }
  throw new Error(`there is no ${selector} ${text ?? ""}`);
};
export const click = async (selector, text) => (await find(selector, text)).click();

export const run = (script) => {
  localStorage.setItem("test", "kept by the web view"); // for the test to find, so that it looks in the right place
  return script().catch((e) => report(`broken: ${e}`)).then(() => report("done"));
};
