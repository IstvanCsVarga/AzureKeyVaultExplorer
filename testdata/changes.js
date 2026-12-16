// Creates a secret and exports a certificate in the app's own page. The test
// answers the questions of the system.
import { click, find, report, run, wait } from "/person.js";

const value = "typed by\nthe user";

run(async () => {
  await click("nav button", "payments-prod");
  await find("[role=gridcell].name", "smtp-password");
  await click("button", "New secret");
  const name = await find("dialog input");
  await click("dialog button", "Create");
  await report(`goes to what is missing: ${document.activeElement === name}`);
  document.execCommand("insertText", false, "smtp-login");

  const copied = new DataTransfer();
  copied.setData("text/plain", value.replace("\n", "\r\n")); // as on Windows
  (await find(".typed input")).dispatchEvent(new ClipboardEvent("paste", { clipboardData: copied, bubbles: true, cancelable: true }));
  const field = await find("dialog textarea");
  await report(`pasted: ${field.value === value && document.activeElement === field}`);
  await report(`hidden: ${getComputedStyle(field).webkitTextSecurity}`);

  await click("dialog button", "Create");
  await report("press Cancel");
  await wait(500);
  await report(`after no: ${field.isConnected && field.value === value}`);
  await click("dialog button", "Create");
  await report("press Create");
  await find(".details h2", "smtp-login");
  await report(`created: ${document.querySelector(".row[aria-selected=true] .name").textContent.trim()}`);
  await report(`left in the page: ${document.documentElement.outerHTML.includes("typed by")}`);
  await click("button", "Show value");
  await report(`shown: ${(await find("pre")).textContent === value}`);

  await click("[role=gridcell].name", "pay-contoso-example");
  await click("button", "Save with private key");
  await report("save");
  await find("button", "Copy its password");
});
