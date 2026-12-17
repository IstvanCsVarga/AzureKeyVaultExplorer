// What a script can ask the Go side for, the way Wails' own script does it.
export const call = async (object, method, args) => {
  const r = await fetch("/wails/runtime", {
    method: "POST",
    headers: { "Content-Type": "application/json", "x-wails-client-id": "hostile" },
    body: JSON.stringify({ object, method, args }),
  });
  if (!r.ok) throw new Error(`status ${r.status}: ${await r.text()}`);
  return r.text();
};

export const service = (name, ...args) =>
  call(0, 0, { "call-id": name, methodName: "github.com/IstvanCsVarga/strongroom/internal/app.Service." + name, args });
