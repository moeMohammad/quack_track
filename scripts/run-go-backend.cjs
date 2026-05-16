const { spawn } = require("node:child_process");
const path = require("node:path");

const backendDir = path.resolve(__dirname, "..", "backend-go");
const backendArgs = ["run", "./cmd/quacktrack", ...process.argv.slice(2)];

const child = spawn("go", backendArgs, {
  cwd: backendDir,
  env: {
    ...process.env,
    GOCACHE: process.env.GOCACHE || "/tmp/quacktrack-go-build",
    GOMODCACHE: process.env.GOMODCACHE || "/tmp/quacktrack-go-mod",
  },
  stdio: "inherit",
});

for (const signal of ["SIGINT", "SIGTERM"]) {
  process.on(signal, () => {
    if (!child.killed) {
      child.kill(signal);
    }
  });
}

child.on("error", (error) => {
  console.error("Failed to start Go backend:", error.message);
  process.exit(1);
});

child.on("exit", (code, signal) => {
  if (signal) {
    process.kill(process.pid, signal);
    return;
  }

  process.exit(code ?? 1);
});
