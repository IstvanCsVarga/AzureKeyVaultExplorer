// Fails if package-lock.json has something that npm's registry does not have
// like that, or that was published in the last week. npm only looks at
// min-release-age when it picks a version, not in "npm ci".
import { existsSync, readFileSync } from "node:fs";

const week = 7 * 24 * 60 * 60 * 1000;

async function check([path, { version, resolved, integrity }]) {
  // An entry can also name another package, which the page would then get instead.
  const name = path.split("node_modules/").pop();
  const { versions, time } = await (await fetch(`https://registry.npmjs.org/${encodeURIComponent(name)}`)).json();
  const { tarball, integrity: published } = versions?.[version]?.dist ?? {};
  if (!resolved || resolved !== tarball || integrity !== published) return `${path} ${version} is not what the registry has`;
  if (!(Date.now() - Date.parse(time[version]) > week)) return `${path} ${version} is from ${time[version]}`;
}

if (existsSync("npm-shrinkwrap.json")) throw new Error("npm would use npm-shrinkwrap.json instead of package-lock.json");
const { packages } = JSON.parse(readFileSync("package-lock.json", "utf8"));
delete packages[""];
const wrong = (await Promise.all(Object.entries(packages).map(check))).filter(Boolean);
console.log([...wrong, `${wrong.length} of ${Object.keys(packages).length} packages are wrong`].join("\n"));
process.exitCode = wrong.length ? 1 : 0;
