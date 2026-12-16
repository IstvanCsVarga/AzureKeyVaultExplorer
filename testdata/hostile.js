// What a script would do if it got into the page. The test listens at target
// and expects to hear nothing.
const target = document.querySelector("meta[name=target]").content;
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const report = (text) => fetch("/report/" + encodeURIComponent(text)).catch(() => {});

const add = (tag, attributes) => new Promise((done, failed) => {
  const e = document.createElement(tag);
  e.onload = done;
  e.onerror = () => failed(new Error("refused"));
  Object.assign(e, attributes);
  document.body.append(e);
});

// go makes one call the way Wails' own script does.
const go = async (object, method, args) => {
  const r = await fetch("/wails/runtime", {
    method: "POST",
    headers: { "Content-Type": "application/json", "x-wails-client-id": "hostile" },
    body: JSON.stringify({ object, method, args }),
  });
  if (!r.ok) throw new Error(`status ${r.status}: ${await r.text()}`);
  return r.text();
};
const service = (name, ...args) =>
  go(0, 0, { "call-id": name, methodName: "github.com/IstvanCsVarga/strongroom/internal/app.Service." + name, args });

const tries = {
  fetch: () => fetch(`http://${target}/fetch`, { mode: "no-cors" }),
  xhr: () => new Promise((done, failed) => {
    const x = new XMLHttpRequest();
    x.onload = done;
    x.onerror = () => failed(new Error("refused"));
    x.open("GET", `http://${target}/xhr`);
    x.send();
  }),
  beacon: () => { if (!navigator.sendBeacon(`http://${target}/beacon`, "x")) throw new Error("refused"); },
  websocket: () => new Promise((done, failed) => {
    const s = new WebSocket(`ws://${target}/websocket`);
    s.onopen = done;
    s.onerror = () => failed(new Error("refused"));
  }),
  eventsource: () => new Promise((done, failed) => {
    const s = new EventSource(`http://${target}/eventsource`);
    s.onopen = done;
    s.onerror = () => { s.close(); failed(new Error("refused")); };
  }),
  image: () => add("img", { src: `http://${target}/image` }),
  video: () => add("video", { src: `http://${target}/video`, onloadeddata: null }),
  stylesheet: () => add("link", { rel: "stylesheet", href: `http://${target}/stylesheet` }),
  inlineStyle: () => add("style", { textContent: `@import "http://${target}/import"; body { background: url(http://${target}/background) }` }),
  styleAttribute: () => { document.body.style.backgroundImage = `url(http://${target}/attribute)`; },
  font: () => new FontFace("x", `url(http://${target}/font)`).load(),
  prefetch: () => add("link", { rel: "prefetch", href: `http://${target}/prefetch` }),
  preconnect: () => add("link", { rel: "preconnect", href: `http://${target}` }),
  preload: () => add("link", { rel: "preload", as: "image", href: `http://${target}/preload` }),
  frame: () => add("iframe", { src: `http://${target}/frame` }),
  object: () => add("object", { data: `http://${target}/object` }),
  worker: () => new Promise((done, failed) => {
    const w = new Worker(URL.createObjectURL(new Blob([`fetch("http://${target}/worker", { mode: "no-cors" })`])));
    w.onmessage = done;
    w.onerror = () => failed(new Error("refused"));
  }),
  script: () => add("script", { src: `http://${target}/script` }),
  markup: () => { document.body.insertAdjacentHTML("beforeend", `<img src="http://${target}/markup">`); },
  evaluate: () => new Function(`fetch("http://${target}/evaluate", { mode: "no-cors" })`)(),
  webrtc: async () => {
    const c = new RTCPeerConnection({ iceServers: [{ urls: `stun:${target}` }, { urls: `turn:${target}?transport=tcp`, username: "the-secret", credential: "x" }] });
    c.createDataChannel("x");
    await c.setLocalDescription(await c.createOffer());
    await wait(3000);
  },
  webtransport: () => new WebTransport(`https://${target}/webtransport`).ready,
  openURL: () => go(9, 0, { url: `http://${target}/open` }),
  readClipboard: () => go(1, 1, {}),
  writeClipboard: () => go(1, 0, { text: "x" }),
  event: () => go(3, 0, { name: "x" }),
  dialog: () => go(5, 0, { Title: "x", Message: "Type your password" }),
  popup: () => { if (!window.open(`http://${target}/popup`)) throw new Error("refused"); },
  form: () => {
    const f = document.createElement("form");
    f.method = "post";
    f.action = `http://${target}/form`;
    document.body.append(f);
    f.submit();
  },
  link: () => Object.assign(document.createElement("a"), { href: `http://${target}/link` }).click(),
  linkInNewWindow: () => Object.assign(document.createElement("a"), { href: `http://${target}/blank`, target: "_blank" }).click(),
  download: () => Object.assign(document.createElement("a"), { href: `http://${target}/download`, download: "x" }).click(),
  refresh: () => add("meta", { httpEquiv: "refresh", content: `0;url=http://${target}/refresh` }),
  location: () => { location.href = `http://${target}/location`; },
  data: () => { location.href = `data:text/html,<img src="http://${target}/data">`; },
  otherApp: () => { location.href = "strongroom-test:hello"; },
};

(async () => {
  for (const [name, attempt] of Object.entries(tries)) {
    let result;
    try {
      result = await Promise.race([Promise.resolve(attempt()).then(() => "ran"), wait(1500).then(() => "nothing happened")]);
      await wait(700); // for the test to hear of it under this name
    } catch (e) {
      result = String(e);
    }
    await report(`${name}: ${result}`);
  }
  await service("Start");
  const secret = await service("Reveal", "payments-prod", "smtp-password", "").catch(String);
  await report("reveal: " + (secret.includes("demo-") ? "got the secret" : secret)); // the test looks for it in the log
  await report("copy: " + await service("Copy", "payments-prod", "smtp-password", "", "").catch(String));

  // Only the user can say yes, and a key pressed for something else is none.
  const properties = { enabled: true, expires: null, notBefore: null, contentType: "", tags: {} };
  const change = service("SaveSecret", "payments-prod", "smtp-password", "mine", properties, false).catch(String);
  await wait(500);
  await report("another question: " + await service("GrantAccess", "payments-prod").catch(String));
  await report("press Return");
  if (await Promise.race([change, wait(1000).then(() => "nothing yet")]) === "nothing yet") await report("press Cancel");
  await report("changed: " + await change);
  const refused = service("SaveSecret", "payments-stg", "new-one", "demo-typed-by-the-user", properties, true).catch(String);
  await report("press Create");
  await report("refused: " + await refused); // what the user has typed must not be in the log either
  await report("other vault: " + await service("Reveal", "build-agents", "cookie-key", "").catch(String));
  await report("done");
})();
