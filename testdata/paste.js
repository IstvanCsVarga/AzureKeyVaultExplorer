// Puts secrets into their field as people do it on Linux: with the middle
// button, which inserts what is selected somewhere, and with the keyboard.
import { click, find, report, run, wait } from "/person.js";

run(async () => {
  await click("nav button", "payments-prod");
  await find("[role=gridcell].name", "smtp-password");
  for (const how of ["middle button", "keyboard"]) {
    await click("button", "New secret");
    const field = await find(".typed input");
    field.focus();
    const { left, top, width, height } = field.getBoundingClientRect();
    await report(`${how} at ${Math.round(left + width / 2)} ${Math.round(top + height / 2)}`);
    for (let i = 0; i < 60 && !field.value; i++) await wait(50);
    await click("button", "Show the value");
    await report(`${how}: ${JSON.stringify((await find(".typed input, .typed textarea")).value)}`);
    await click("dialog button", "Cancel");
  }
});
