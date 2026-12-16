// Copies the square country flags from flag-icons (MIT) into public/flags/,
// so the site serves them itself. Runs before `next dev` and `next build`.
import { copyFile, mkdir, readdir } from "node:fs/promises";
import { fileURLToPath } from "node:url";

const from = fileURLToPath(new URL("../node_modules/flag-icons/flags/1x1/", import.meta.url));
const to = fileURLToPath(new URL("../public/flags/", import.meta.url));

await mkdir(to, { recursive: true });
const files = (await readdir(from)).filter((f) => f.endsWith(".svg"));
await Promise.all(files.map((f) => copyFile(from + f, to + f)));
await copyFile(fileURLToPath(new URL("../node_modules/flag-icons/LICENSE", import.meta.url)), to + "LICENSE.txt");
console.log(`copy-flags: ${files.length} flags`);
