import { spawn, spawnSync } from "node:child_process";
import fs from "node:fs";
import path from "node:path";
import readline from "node:readline";
import { fileURLToPath } from "node:url";

const rootDir = path.dirname(fileURLToPath(import.meta.url));
const isWin = process.platform === "win32";

const services = [
  {
    name: "api",
    color: "\x1b[36m",
    cmd: "go",
    args: ["run", "./cmd/api"],
    cwd: path.join(rootDir, "backend"),
  },
  {
    name: "worker",
    color: "\x1b[33m",
    cmd: "go",
    args: ["run", "./cmd/worker"],
    cwd: path.join(rootDir, "backend"),
  },
  {
    name: "next",
    color: "\x1b[32m",
    cmd: isWin ? "npm.cmd" : "npm",
    args: ["run", "dev"],
    cwd: path.join(rootDir, "client"),
  },
];

const reset = "\x1b[0m";
const dim = "\x1b[2m";

for (const envPath of [
  path.join(rootDir, "backend", ".env"),
  path.join(rootDir, "client", ".env.local"),
]) {
  if (!fs.existsSync(envPath)) {
    console.warn(`[dev] missing ${path.relative(rootDir, envPath)}`);
  }
}

const children = [];
let shuttingDown = false;

function killTree(pid) {
  if (!pid) return;
  if (isWin) {
    spawnSync("taskkill", ["/PID", String(pid), "/T", "/F"], { stdio: "ignore" });
  } else {
    try {
      process.kill(-pid, "SIGTERM");
    } catch {
      try {
        process.kill(pid, "SIGTERM");
      } catch {
        // already exited
      }
    }
  }
}

function shutdown(exitCode = 0) {
  if (shuttingDown) return;
  shuttingDown = true;
  console.log(`\n${dim}[dev] stopping api, worker, and next...${reset}`);
  for (const child of children) {
    if (child.exitCode === null) {
      killTree(child.pid);
    }
  }
  process.exit(exitCode);
}

function pipeStream(stream, prefix, isErr = false) {
  if (!stream) return;
  const rl = readline.createInterface({ input: stream });
  rl.on("line", (line) => {
    const out = isErr ? process.stderr : process.stdout;
    out.write(`${prefix} ${line}\n`);
  });
}

console.log(`${dim}[dev] starting api, worker, and next (Ctrl+C to stop all)${reset}`);

for (const svc of services) {
  const prefix = `${svc.color}[${svc.name.padEnd(6)}]${reset}`;
  const child = spawn(svc.cmd, svc.args, {
    cwd: svc.cwd,
    env: { ...process.env, FORCE_COLOR: "1" },
    stdio: ["ignore", "pipe", "pipe"],
    shell: isWin && svc.cmd.endsWith(".cmd"),
    detached: !isWin,
  });

  children.push(child);
  pipeStream(child.stdout, prefix, false);
  pipeStream(child.stderr, prefix, true);

  child.on("error", (err) => {
    console.error(`${prefix} failed to start: ${err.message}`);
  });

  child.on("exit", (code) => {
    if (!shuttingDown) {
      console.log(`${prefix} exited with code ${code ?? 0}`);
    }
  });
}

process.on("SIGINT", () => shutdown(0));
process.on("SIGTERM", () => shutdown(0));
