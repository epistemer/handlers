import * as assert from 'assert';
import * as path from 'path';
import * as vscode from 'vscode';
import { systemProbe } from '../resolve';

type HandlersAPI = { state(): 'running' | 'off'; settled(): Promise<void> };

async function api(): Promise<HandlersAPI> {
	const ext = vscode.extensions.getExtension<HandlersAPI>('epistemer.handlers');
	assert.ok(ext, 'expected the handlers extension');
	return ext.isActive ? ext.exports : await ext.activate();
}

suite('handlers Extension Test Suite', () => {
	// The test instance keeps its user data between runs: start from, and
	// leave, the default setting.
	const clear = () =>
		vscode.workspace.getConfiguration('handlers').update('command', undefined, vscode.ConfigurationTarget.Global);
	suiteSetup(async () => {
		await clear();
		await (await api()).settled();
	});
	suiteTeardown(clear);

	// Runs first, on default settings: the fixture's go.mod has no handlers
	// tool, so the extension must stay off instead of crashing in a loop.
	test('stays off, without errors, where the module has no handlers tool', async function () {
		this.timeout(30000);
		if (systemProbe.handlersOnPath()) {
			this.skip(); // handlers on PATH would rightly start the server.
		}
		const folders = vscode.workspace.workspaceFolders;
		assert.ok(folders && folders.length > 0, 'expected test-fixture workspace folder');
		const doc = await vscode.workspace.openTextDocument(
			vscode.Uri.file(path.join(folders[0].uri.fsPath, 'handlers.go'))
		);
		await vscode.window.showTextDocument(doc);
		const handlers = await api();
		await handlers.settled();
		assert.strictEqual(handlers.state(), 'off');
		assert.deepStrictEqual(
			vscode.languages.getDiagnostics(doc.uri).filter((d) => d.source === 'handlers'),
			[]
		);
	});

	test('reports duplicate key diagnostic from handlers lsp', async function () {
		this.timeout(30000);

		const handlersBin = process.env.HANDLERS_BIN;
		if (handlersBin) {
			await vscode.workspace
				.getConfiguration('handlers')
				.update('command', [handlersBin, 'lsp'], vscode.ConfigurationTarget.Global);
		}

		const folders = vscode.workspace.workspaceFolders;
		assert.ok(folders && folders.length > 0, 'expected test-fixture workspace folder');
		const fileUri = vscode.Uri.file(path.join(folders[0].uri.fsPath, 'handlers.go'));

		const doc = await vscode.workspace.openTextDocument(fileUri);
		await vscode.window.showTextDocument(doc);

		const diags = await waitForHandlersDiagnostics(doc.uri, 20000);
		assert.ok(diags.length > 0, 'expected diagnostics from handlers lsp');

		const dup = diags.find((d) => d.message.includes('also at'));
		assert.ok(
			dup,
			`expected duplicate key diagnostic ("also at"), got: ${diags.map((d) => d.message).join('; ')}`
		);
		assert.strictEqual(dup.severity, vscode.DiagnosticSeverity.Error);
		assert.strictEqual(dup.source, 'handlers');
	});
});

function waitForHandlersDiagnostics(
	uri: vscode.Uri,
	timeoutMs: number
): Promise<vscode.Diagnostic[]> {
	const existing = vscode.languages
		.getDiagnostics(uri)
		.filter((d) => d.source === 'handlers');
	if (existing.length > 0) {
		return Promise.resolve(existing);
	}

	return new Promise((resolve, reject) => {
		const timer = setTimeout(() => {
			sub.dispose();
			reject(new Error(`timed out after ${timeoutMs}ms waiting for handlers diagnostics on ${uri.toString()}`));
		}, timeoutMs);

		const sub = vscode.languages.onDidChangeDiagnostics((e) => {
			if (!e.uris.some((u) => u.toString() === uri.toString())) {
				return;
			}
			const found = vscode.languages
				.getDiagnostics(uri)
				.filter((d) => d.source === 'handlers');
			if (found.length > 0) {
				clearTimeout(timer);
				sub.dispose();
				resolve(found);
			}
		});
	});
}
