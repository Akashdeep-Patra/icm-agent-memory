// Build the local workspace React app into cmd/icm/uidist for go:embed.
// Uses the esbuild and React packages already present in editors/vscode.
import { build } from "../editors/vscode/node_modules/esbuild/lib/main.js";
import { copyFileSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));
const out = join(here, "..", "cmd", "icm", "uidist");
mkdirSync(out, { recursive: true });
await build({
  entryPoints: [join(here, "src", "main.tsx")],
  bundle: true,
  minify: true,
  format: "iife",
  target: ["es2020"],
  jsx: "automatic",
  outfile: join(out, "app.js"),
  loader: { ".css": "css" },
  nodePaths: [join(here, "..", "editors", "vscode", "node_modules")],
  define: { "process.env.NODE_ENV": '"production"' },
});
copyFileSync(join(here, "index.html"), join(out, "index.html"));
console.log("built workspace UI into", out);
