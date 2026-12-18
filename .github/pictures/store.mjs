// The pictures for the listing in the Microsoft Store, from the demo.
const scale = Number(process.env.SCALE ?? 2);
const open = (s) => `[...document.querySelectorAll(".open-vault:not([hidden]) ${s}")].length > 0`;

export default async (p) => {
  const start = async (scheme) => {
    await p.size(1366, 768, scale);
    await p.scheme(scheme);
    await p.goto();
    await p.until(`!!document.querySelector(".vault")`, 20000);
    await p.wait(500);
  };
  const vault = async (name, ready = ".rows .row") => {
    await p.click(".vault > button", name);
    await p.until(open(ready));
    await p.wait(700);
  };
  const rest = async () => { await p.move(2, 760); await p.wait(250); };

  await start("light");
  for (const v of ["payments-prod", "web-prod"]) if (!(await p.js(`!!document.querySelector('[aria-label="Unpin ${v}"]')`))) {
    await p.move(...(await p.at(".vault > button", v)));
    await p.wait(100);
    await p.click(".vault button", `Pin ${v}`);
    await p.wait(300);
  }

  // 1. A secret is copied without being shown.
  await start("light");
  await vault("web-prod");
  await vault("payments-prod");
  await p.click(".rows .row .name span", "orders-db-password");
  await p.wait(900);
  await p.click("button", "Copy value");
  await p.wait(1500);
  await rest();
  await p.shot("1-copy");

  // 2. Why a vault refuses, and what helps.
  await start("light");
  await vault("payments-prod");
  await vault("people-prod", ".trouble");
  await rest();
  await p.shot("2-refused");
  await vault("finance-prod", ".trouble");
  await rest();
  await p.shot("7-firewall");

  // 3. Find a vault by a part of its name.
  await start("light");
  await vault("payments-prod");
  await p.click('input[aria-label="Find a vault"]');
  await p.type("pay");
  await p.wait(500);
  await p.shot("3-find");

  // 4. A certificate with its versions, in the dark.
  await start("dark");
  await vault("payments-prod");
  await p.click(".rows .row .name span", "bank-mutual-tls");
  await p.wait(1000);
  await rest();
  await p.shot("4-certificate");

  // 5. Deleted secrets come back.
  await p.click(".open-vault:not([hidden]) button", "Deleted secrets");
  await p.wait(900);
  await p.shot("5-deleted");
  await p.key("Escape");
  await p.wait(300);

  // 6. A new secret with a random value.
  await start("light");
  await vault("payments-prod");
  await p.click(".open-vault:not([hidden]) button", "New secret");
  await p.wait(700);
  await p.type("stripe-webhook-secret");
  await p.click("dialog button", "Generate a random value");
  await p.wait(500);
  await rest();
  await p.shot("6-new");
};
