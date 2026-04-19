const { spawn } = require("node:child_process");
const path = require("node:path");

const backendDir = path.resolve(__dirname, "..", "backend");
const backendArgs = ["spring-boot:run", ...process.argv.slice(2)];
const command =
  process.platform === "win32"
    ? {
        executable: "cmd.exe",
        args: ["/c", "mvnw.cmd", ...backendArgs],
      }
    : {
        executable: "./mvnw",
        args: backendArgs,
      };

const child = spawn(command.executable, command.args, {
  cwd: backendDir,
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
  console.error(
    `Failed to start backend with ${command.executable}:`,
    error.message,
  );
  process.exit(1);
});

child.on("exit", (code, signal) => {
  if (signal) {
    process.kill(process.pid, signal);
    return;
  }

  process.exit(code ?? 1);
});
