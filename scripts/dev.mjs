import { existsSync } from "node:fs";
import path from "node:path";
import { spawn, spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const rootDir = path.resolve(__dirname, "..");
const webDir = path.join(rootDir, "web");
const isWindows = process.platform === "win32";

function resolveBun() {
  if (process.env.BUN) {
    return process.env.BUN;
  }
  const execName = path.basename(process.execPath).toLowerCase();
  if (execName === "bun" || execName === "bun.exe") {
    return process.execPath;
  }
  return "bun";
}

const bunBin = resolveBun();

function ensureWebDependencies() {
  if (existsSync(path.join(webDir, "node_modules"))) {
    return;
  }
  console.log("[dev] web/node_modules missing, running bun install...");
  const result = spawnSync(bunBin, ["install"], {
    cwd: webDir,
    stdio: "inherit",
  });
  if (result.error || result.status !== 0) {
    const code = result.status ?? 1;
    console.error(`[dev] Failed to install frontend dependencies (exit ${code})`);
    process.exit(code);
  }
}

function pipePrefixed(stream, prefix, target) {
  let buffer = "";
  stream.setEncoding("utf8");
  stream.on("data", (chunk) => {
    buffer += chunk;
    const lines = buffer.split(/\r?\n/);
    buffer = lines.pop() ?? "";
    for (const line of lines) {
      target.write(`${prefix} ${line}\n`);
    }
  });
  stream.on("end", () => {
    const trimmed = buffer.replace(/\r$/, "");
    if (trimmed.length > 0) {
      target.write(`${prefix} ${trimmed}\n`);
    }
  });
}

function killProcessTree(child) {
  if (!child.pid) {
    return;
  }
  if (isWindows) {
    spawnSync("taskkill", ["/PID", String(child.pid), "/T", "/F"], {
      stdio: "ignore",
    });
    return;
  }
  try {
    process.kill(-child.pid, "SIGTERM");
  } catch {
    try {
      child.kill("SIGTERM");
    } catch {
      // Process already exited.
    }
  }
}

ensureWebDependencies();

console.log("[dev] Starting Go API (:3434) and Vite frontend (:5173)...");

const children = [];
let shuttingDown = false;

function spawnService(name, cmd, args, cwd) {
  const child = spawn(cmd, args, {
    cwd,
    stdio: ["ignore", "pipe", "pipe"],
    detached: !isWindows,
    env: process.env,
  });

  pipePrefixed(child.stdout, `[${name}]`, process.stdout);
  pipePrefixed(child.stderr, `[${name}]`, process.stderr);

  child.on("error", (err) => {
    console.error(`[${name}] Failed to start: ${err.message}`);
    shutdown(1);
  });

  child.on("exit", (code, signal) => {
    if (shuttingDown) {
      return;
    }
    const reason = signal ? `signal ${signal}` : `code ${code ?? 0}`;
    console.log(`[${name}] Exited (${reason}), stopping dev environment...`);
    shutdown(code ?? 1);
  });

  children.push(child);
  return child;
}

function shutdown(exitCode) {
  if (shuttingDown) {
    return;
  }
  shuttingDown = true;

  for (const child of children) {
    killProcessTree(child);
  }

  if (isWindows) {
    process.exit(exitCode);
  }

  setTimeout(() => {
    for (const child of children) {
      if (child.pid) {
        try {
          process.kill(-child.pid, "SIGKILL");
        } catch {
          // Process group already terminated.
        }
      }
    }
    process.exit(exitCode);
  }, 300).unref();
}

process.on("SIGINT", () => {
  console.log("\n[dev] Shutting down...");
  shutdown(0);
});

process.on("SIGTERM", () => {
  shutdown(0);
});

spawnService("api", "go", ["run", "./cmd/api"], rootDir);
spawnService("web", bunBin, ["run", "dev"], webDir);
