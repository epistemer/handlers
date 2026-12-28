import * as vscode from "vscode";
import {
  CloseAction,
  ErrorAction,
  LanguageClient,
  LanguageClientOptions,
  RevealOutputChannelOn,
  ServerOptions,
  State,
} from "vscode-languageclient/node";
import * as path from "path";
import { moduleRoot, resolve, systemProbe } from "./resolve";

/** What the extension exposes to its tests. */
export interface HandlersAPI {
  /** "running" once a server started, "off" before or without one. */
  state(): "running" | "off";
  /** Resolves when every Go document seen so far has been considered. */
  settled(): Promise<void>;
}

let client: LanguageClient | undefined;
let output: vscode.OutputChannel | undefined;
// Modules (or files outside any module) already found unable to run the
// server, so a module is probed once until its go.mod or the setting changes.
const misses = new Set<string>();
let pending: Promise<void> = Promise.resolve();

/** The user's own handlers.command, when they set one at any level. */
function explicitCommand(): string[] | undefined {
  const info = vscode.workspace.getConfiguration("handlers").inspect<string[]>("command");
  const set = info?.workspaceFolderValue ?? info?.workspaceValue ?? info?.globalValue;
  return Array.isArray(set) && set.length > 0 && set[0] ? set : undefined;
}

function isGoFile(doc: vscode.TextDocument): boolean {
  return doc.languageId === "go" && doc.uri.scheme === "file";
}

/** Considers doc: starts the server if none runs and doc's module can run one. */
function consider(doc: vscode.TextDocument): Promise<void> {
  if (!isGoFile(doc)) {
    return pending;
  }
  pending = pending.then(() => tryStart(doc.uri.fsPath)).catch((err) => {
    output?.appendLine(`handlers: ${String(err)}`);
  });
  return pending;
}

async function tryStart(file: string): Promise<void> {
  if (client) {
    return;
  }
  // A module already found unable to run the server isn't probed again
  // until its go.mod or the setting changes.
  const where = moduleRoot(path.dirname(file), systemProbe.exists) ?? file;
  if (misses.has(where)) {
    return;
  }
  if (where !== file) {
    output?.appendLine(`handlers: looking for the handlers tool in ${where} (the first build can take a while)`);
  }
  const res = await resolve(file, explicitCommand(), systemProbe);
  if (res.kind === "none") {
    if (res.transient) {
      // Not cached: the next Go file from this module tries again.
      output?.appendLine(`handlers: route diagnostics are off for now: ${res.reason}`);
      return;
    }
    misses.add(where);
    output?.appendLine(`handlers: route diagnostics are off here: ${res.reason}.`);
    return;
  }
  const serverOptions: ServerOptions = {
    command: res.command,
    args: res.args,
    options: { cwd: res.cwd },
  };
  const clientOptions: LanguageClientOptions = {
    documentSelector: [{ scheme: "file", language: "go" }],
    outputChannel: output,
    revealOutputChannelOn: RevealOutputChannelOn.Never,
    // A server that can't initialise won't do better on a retry.
    initializationFailedHandler: () => false,
    errorHandler: {
      error: () => ({ action: ErrorAction.Continue }),
      closed: () => ({
        action: CloseAction.DoNotRestart,
        message: "The handlers language server stopped; see the handlers output for why.",
      }),
    },
  };
  output?.appendLine(`handlers: starting ${res.command} ${res.args.join(" ")} (${res.via}) in ${res.cwd}`);
  const next = new LanguageClient("handlers", "handlers", serverOptions, clientOptions);
  client = next;
  // A server that stops isn't restarted (DoNotRestart): forget it, and its
  // module, so a Go file from another module can start one.
  next.onDidChangeState((e) => {
    if (e.newState === State.Stopped && client === next) {
      client = undefined;
      misses.add(where);
    }
  });
  try {
    await next.start();
  } catch (err) {
    if (client === next) {
      client = undefined;
    }
    misses.add(where);
    output?.appendLine(`handlers: the server didn't start: ${String(err)}`);
    await stopQuietly(next);
  }
}

async function stopQuietly(c: LanguageClient | undefined): Promise<void> {
  if (!c) {
    return;
  }
  try {
    await c.stop();
  } catch {
    // A client that never started can't stop cleanly; there is nothing to undo.
  }
}

/** Forgets every miss and considers the open Go documents again. */
async function reconsider(restart: boolean): Promise<void> {
  misses.clear();
  if (restart && client) {
    const prev = client;
    client = undefined;
    await stopQuietly(prev);
  }
  for (const doc of vscode.workspace.textDocuments) {
    void consider(doc);
  }
  await pending;
}

export function activate(context: vscode.ExtensionContext): HandlersAPI {
  output = vscode.window.createOutputChannel("handlers");
  context.subscriptions.push(output);

  context.subscriptions.push(
    vscode.workspace.onDidOpenTextDocument((doc) => void consider(doc)),
    vscode.workspace.onDidChangeConfiguration((e) => {
      if (e.affectsConfiguration("handlers.command")) {
        void reconsider(true);
      }
    })
  );

  // A go.mod that gains the tool (go get -tool …) makes its module eligible.
  const watcher = vscode.workspace.createFileSystemWatcher("**/go.mod");
  const onGoMod = () => {
    if (!client) {
      void reconsider(false);
    }
  };
  watcher.onDidCreate(onGoMod);
  watcher.onDidChange(onGoMod);
  context.subscriptions.push(watcher);

  for (const doc of vscode.workspace.textDocuments) {
    void consider(doc);
  }

  return {
    state: () => (client ? "running" : "off"),
    settled: () => pending,
  };
}

export function deactivate(): Thenable<void> | undefined {
  const c = client;
  client = undefined;
  return stopQuietly(c);
}
