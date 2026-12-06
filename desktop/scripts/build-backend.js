const { execFileSync } = require("child_process");
const fs = require("fs");
const path = require("path");

function parseArg(name) {
  const prefix = `--${name}=`;
  const hit = process.argv.find((a) => a.startsWith(prefix));
  return hit ? hit.slice(prefix.length) : "";
}

const repoRoot = path.resolve(__dirname, "..", "..");
const outDir = path.resolve(__dirname, "..", "resources", "bin");
fs.mkdirSync(outDir, { recursive: true });

const platformMap = { win32: "windows", darwin: "darwin", linux: "linux" };
const archMap = { x64: "amd64", arm64: "arm64", ia32: "386" };

const targetOS = parseArg("os") || platformMap[process.platform] || "linux";
const targetArch = parseArg("arch") || archMap[process.arch] || "amd64";
const binName = targetOS === "windows" ? "investool.exe" : "investool";
const outPath = path.join(outDir, binName);

const env = { ...process.env, GOOS: targetOS, GOARCH: targetArch };
console.log(`[build-backend] compiling Go backend (${targetOS}/${targetArch}) -> ${outPath}`);

execFileSync("go", ["build", "-o", outPath, "."], {
  cwd: repoRoot,
  env,
  stdio: "inherit",
});

console.log(`[build-backend] done: ${outPath}`);
