// Asks for a change between the two clicks of a double click. The test makes
// them where the button that means yes is going to be.
import { report, run, wait } from "/person.js";
import { service } from "/service.js";

const properties = { enabled: true, expires: null, notBefore: null, contentType: "", tags: {} };
/** ask gets a refusal from Azure if somebody says yes, and nothing for a no. */
const ask = () => service("SaveSecret", "payments-stg", "new-one", "mine", null, properties).catch(String);
/** yes clicks like a person: again if nothing happens, because the button is still off. */
const yes = async (answer) => {
  do await report("click on yes");
  while (await Promise.race([answer.then(() => false), wait(2000).then(() => true)]));
  return answer;
};

run(async () => {
  await service("Start");
  const first = ask();
  await wait(2000);
  await report(`after two seconds: ${await yes(first)}`);

  document.body.textContent = "some words to read ".repeat(60);
  document.body.style.fontSize = "60px";
  const second = new Promise((done) => addEventListener("mousedown", () => done(ask()), { once: true }));
  await wait(500);
  await report("double click");
  await report(`by a double click: ${await Promise.race([second, wait(2500).then(() => "not answered")])}`);
  await report(`after that: ${await yes(second)}`);
});
