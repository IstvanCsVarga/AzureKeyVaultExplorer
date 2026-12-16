// Says how the system's own parts look, and again whenever that changes.
const dark = matchMedia("(prefers-color-scheme: dark)");
const report = (text) => fetch("/report/" + encodeURIComponent(text)).catch(() => {});

let looks = 0;
const look = async () => {
  await report(`look ${++looks}: ${dark.matches ? "dark" : "light"}`);
  if (looks === 3) await report("done");
};
dark.addEventListener("change", look);
look();
setTimeout(() => report("done"), 10_000);
