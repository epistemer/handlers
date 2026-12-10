// Finding the handlers language server for a Go file, without VS Code, so it
// can be unit-tested. The order is the agent hooks' (dev/claude-plugin
// bin/handlers-hook): the module's own tool, then `handlers` on PATH, then
// nothing.

import { execFile } from "child_process";
import * as fs from "fs";
import * as path from "path";

/** How to start the server, or why it can't start. */
export type Resolution =
  | { kind: "start"; command: string; args: string[]; cwd: string; via: string }
  | { kind: "none"; module: string | undefined; reason: string };

/** What the resolver needs from the system; tests replace it. */
export interface Probe {
  /** Reports whether `go tool -n handlers` succeeds in dir. */
  goToolHandlers(dir: string): Promise<boolean>;
  /** Returns the path of an executable named handlers on PATH, if any. */
  handlersOnPath(): string | undefined;
  /** Reports whether a file exists. */
  exists(file: string): boolean;
}

/** The directory of the nearest go.mod at or above dir, if any. */
export function moduleRoot(dir: string, exists: (f: string) => boolean): string | undefined {
  let d = path.resolve(dir);
  for (;;) {
    if (exists(path.join(d, "go.mod"))) {
      return d;
    }
    const parent = path.dirname(d);
    if (parent === d) {
      return undefined;
    }
    d = parent;
  }
}

/**
 * Resolves the server for the Go file at file. explicit is the user's own
 * handlers.command, when they set one: it is used as written, in the file's
 * module. Otherwise the module's tool wins, then handlers on PATH.
 */
export async function resolve(
  file: string,
  explicit: string[] | undefined,
  probe: Probe
): Promise<Resolution> {
  const module = moduleRoot(path.dirname(file), probe.exists);
  const cwd = module ?? path.dirname(file);
  if (explicit && explicit.length > 0 && explicit[0]) {
    return { kind: "start", command: explicit[0], args: explicit.slice(1), cwd, via: "the handlers.command setting" };
  }
  if (module && (await probe.goToolHandlers(module))) {
    return { kind: "start", command: "go", args: ["tool", "handlers", "lsp"], cwd: module, via: `go tool handlers in ${module}` };
  }
  const onPath = probe.handlersOnPath();
  if (onPath) {
    return { kind: "start", command: onPath, args: ["lsp"], cwd, via: onPath };
  }
  return {
    kind: "none",
    module,
    reason: module
      ? `${module}/go.mod has no tool github.com/epistemer/handlers/cmd/handlers, and no handlers is on PATH`
      : `${file} is in no Go module, and no handlers is on PATH`,
  };
}

/** The real system: go, PATH and the file system. */
export const systemProbe: Probe = {
  goToolHandlers(dir: string): Promise<boolean> {
    return new Promise((done) => {
      execFile("go", ["tool", "-n", "handlers"], { cwd: dir, timeout: 30000 }, (err) => done(!err));
    });
  },
  handlersOnPath(): string | undefined {
    const names = process.platform === "win32" ? ["handlers.exe"] : ["handlers"];
    for (const dir of (process.env.PATH ?? "").split(path.delimiter)) {
      if (!dir) {
        continue;
      }
      for (const name of names) {
        const candidate = path.join(dir, name);
        try {
          fs.accessSync(candidate, fs.constants.X_OK);
          if (fs.statSync(candidate).isFile()) {
            return candidate;
          }
        } catch {
          // Not here.
        }
      }
    }
    return undefined;
  },
  exists(file: string): boolean {
    return fs.existsSync(file);
  },
};
