import * as assert from 'assert';
import * as path from 'path';
import * as vscode from 'vscode';

// Runs with examples/shop as the workspace (the "start" configuration in
// .vscode-test.mjs): a module that declares the handlers tool, on default
// settings, so the extension must find `go tool handlers lsp` by itself.

type HandlersAPI = { state(): 'running' | 'off'; settled(): Promise<void> };

suite('default start', () => {
	suiteSetup(() =>
		vscode.workspace.getConfiguration('handlers').update('command', undefined, vscode.ConfigurationTarget.Global)
	);

	test('starts go tool handlers lsp in a module that declares the tool, and reports a fault', async function () {
		// The first build of the tool can take well over a minute in CI.
		this.timeout(240000);
		const folders = vscode.workspace.workspaceFolders;
		assert.ok(folders && folders.length > 0, 'expected the examples/shop workspace folder');
		const file = vscode.Uri.file(path.join(folders[0].uri.fsPath, 'internal', 'admin', 'admin.go'));
		const doc = await vscode.workspace.openTextDocument(file);
		const editor = await vscode.window.showTextDocument(doc);

		const ext = vscode.extensions.getExtension<HandlersAPI>('epistemer.handlers');
		assert.ok(ext);
		const handlers = ext.isActive ? ext.exports : await ext.activate();
		await handlers.settled();
		assert.strictEqual(handlers.state(), 'running');

		// An unsaved near-miss directive: the server must answer for it.
		const got = waitFor(doc.uri, (d) => d.message.startsWith('not a directive'), 60000);
		await editor.edit((e) => e.insert(new vscode.Position(0, 0), '// h:key broken\n'));
		const diag = await got;
		assert.strictEqual(diag.source, 'handlers');

		await vscode.commands.executeCommand('workbench.action.revertAndCloseActiveEditor');
	});
});

function waitFor(
	uri: vscode.Uri,
	match: (d: vscode.Diagnostic) => boolean,
	timeoutMs: number
): Promise<vscode.Diagnostic> {
	return new Promise((resolve, reject) => {
		const find = () => vscode.languages.getDiagnostics(uri).find((d) => d.source === 'handlers' && match(d));
		const timer = setTimeout(() => {
			sub.dispose();
			reject(new Error(`timed out after ${timeoutMs}ms waiting for a handlers diagnostic on ${uri.toString()}`));
		}, timeoutMs);
		const sub = vscode.languages.onDidChangeDiagnostics((e) => {
			if (!e.uris.some((u) => u.toString() === uri.toString())) {
				return;
			}
			const d = find();
			if (d) {
				clearTimeout(timer);
				sub.dispose();
				resolve(d);
			}
		});
	});
}
