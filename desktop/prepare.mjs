import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const root = path.resolve(here, "..");
const source = path.join(root, "docs", "app");
const assets = path.join(root, "docs", "assets");
const dist = path.join(here, "dist");

fs.rmSync(dist, { recursive: true, force: true });
fs.mkdirSync(dist, { recursive: true });
fs.cpSync(source, dist, { recursive: true });
fs.cpSync(assets, path.join(dist, "assets"), { recursive: true });

for (const file of ["index.html", "app.css", "app.js"]) {
  const target = path.join(dist, file);
  const text = fs.readFileSync(target, "utf8")
    .replaceAll("../assets/", "./assets/")
    .replaceAll("../assets", "./assets");
  fs.writeFileSync(target, text);
}

const index = path.join(dist, "index.html");
const html = fs.readFileSync(index, "utf8");
fs.writeFileSync(index, html.replace(
  "connect-src 'self' http://127.0.0.1:8765 https://*.execute-api.ap-south-1.amazonaws.com",
  "connect-src 'self' http://127.0.0.1:8765 https://*.execute-api.ap-south-1.amazonaws.com ipc: http://ipc.localhost"
));

console.log(`desktop frontend prepared at ${dist}`);