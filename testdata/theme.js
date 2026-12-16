// Says how the system's own parts look, and again whenever that changes: the
// desktop does it twice, and then the user, who may want it the other way round.
import { report, wait } from "./person.js";
import { service } from "./service.js";

const dark = matchMedia("(prefers-color-scheme: dark)");
const choice = { 3: "light", 4: "dark" };

let looks = 0;
const look = async () => {
  const at = ++looks;
  await report(`look ${at}: ${dark.matches ? "dark" : "light"}`);
  await wait(500); // for what the desktop does next
  if (choice[at]) await service("SetTheme", choice[at]);
  if (at === 5) await report("done");
};
dark.addEventListener("change", look);
look();
setTimeout(() => report("done"), 10_000);
