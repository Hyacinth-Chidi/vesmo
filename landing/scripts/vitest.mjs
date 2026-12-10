// Runs Vitest from a working directory whose Windows drive letter is upper
// case. With "c:\..." Vitest loads two copies of itself and every test file
// fails with "failed to find the current suite".
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const root = fileURLToPath(new URL("..", import.meta.url)).replace(/^[a-z]:/, (d) => d.toUpperCase());
const bin = root.replace(/[\/]?$/, "/") + "node_modules/vitest/vitest.mjs";
const r = spawnSync(process.execPath, [bin, ...process.argv.slice(2)], { cwd: root, stdio: "inherit" });
process.exit(r.status ?? 1);
