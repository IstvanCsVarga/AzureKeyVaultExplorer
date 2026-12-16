// Uses the app's own page the way a person does, and notes what Go sends to it.
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const load = window.fetch;
const report = (text) => load("/report/" + encodeURIComponent(text)).catch(() => {});

const sent = [];
window.fetch = async (...args) => {
  const answer = await load(...args);
  sent.push(await answer.clone().text());
  return answer;
};
for (const event of ["error", "unhandledrejection", "securitypolicyviolation"]) {
  addEventListener(event, (e) => report(`broken: ${event} ${e.message ?? e.reason ?? e.violatedDirective}`));
}

const find = async (selector, text) => {
  for (let i = 0; i < 200; i++, await wait(50)) {
    const found = [...document.querySelectorAll(selector)].find(
      (e) => e.getClientRects().length && (!text || e.getAttribute("aria-label") === text || e.textContent.trim() === text),
    );
    if (found) return found;
  }
  throw new Error(`there is no ${selector} ${text ?? ""}`);
};
const click = async (selector, text) => (await find(selector, text)).click();

const use = async () => {
  await click("nav button", "payments-prod");
  const row = await find("[role=gridcell].name", "smtp-password");
  await report(`row: ${row.parentElement.getBoundingClientRect().height}`);
  row.click();
  await click("button", "Show value");
  const value = (await find("pre")).textContent;
  await report(`shown: ${value.slice(0, 5)}`);
  // Whoever selects everything selects the value, too. Only Go may copy it.
  getSelection().selectAllChildren(document.body);
  const copy = new ClipboardEvent("copy", { bubbles: true, cancelable: true });
  getSelection().anchorNode.dispatchEvent(copy);
  await report(`selected: ${getSelection().toString().includes(value)}`);
  await report(`the browser copies it: ${!copy.defaultPrevented}`);
  await wait(1000); // for the test to look at what Linux makes of a selection
  await click("button", "Hide value");
  await wait(100);
  await report(`hidden: ${!document.documentElement.outerHTML.includes(value)}`);
  await click("button", "Copy value");
  await find("button", "Clear now");
  await report(`answers with the value: ${sent.filter((s) => s.includes(value)).length}`);
  await report(`answers with a token: ${sent.filter((s) => s.includes("eyJ")).length}`);
  await report(`fits: ${document.documentElement.scrollWidth <= innerWidth && document.documentElement.scrollHeight <= innerHeight}`);
};
use().catch((e) => report(`broken: ${e}`)).then(() => report("done"));
