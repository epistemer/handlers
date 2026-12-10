import * as assert from 'assert';
import * as path from 'path';
import { moduleRoot, Probe, resolve } from '../resolve';

// A fake system: files that exist, the module directories whose go.mod has
// the tool, and what PATH holds.
function fake(files: string[], toolIn: string[], onPath?: string): Probe {
	const set = new Set(files.map((f) => path.resolve(f)));
	return {
		goToolHandlers: async (dir) => toolIn.map((d) => path.resolve(d)).includes(path.resolve(dir)),
		handlersOnPath: () => onPath,
		exists: (f) => set.has(path.resolve(f)),
	};
}

suite('resolve', () => {
	test('finds the nearest go.mod, not the workspace root', () => {
		const exists = fake(['/repo/go.mod', '/repo/cmd/go.mod'], []).exists;
		assert.strictEqual(moduleRoot('/repo/cmd/internal/x', exists), path.resolve('/repo/cmd'));
		assert.strictEqual(moduleRoot('/repo/internal', exists), path.resolve('/repo'));
		assert.strictEqual(moduleRoot('/elsewhere/x', exists), undefined);
	});

	test('a nested module with the tool starts go tool handlers there', async () => {
		const probe = fake(['/repo/go.mod', '/repo/examples/shop/go.mod'], ['/repo/examples/shop']);
		const res = await resolve('/repo/examples/shop/internal/admin/admin.go', undefined, probe);
		assert.deepStrictEqual(res.kind === 'start' && [res.command, res.args, res.cwd], [
			'go',
			['tool', 'handlers', 'lsp'],
			path.resolve('/repo/examples/shop'),
		]);
	});

	test('a module without the tool and nothing on PATH starts nothing', async () => {
		const probe = fake(['/zp/go.mod'], []);
		const res = await resolve('/zp/handler/admin/orders.go', undefined, probe);
		assert.strictEqual(res.kind, 'none');
		assert.strictEqual(res.kind === 'none' && res.module, path.resolve('/zp'));
		assert.match(res.kind === 'none' ? res.reason : '', /has no tool github\.com\/epistemer\/handlers\/cmd\/handlers/);
	});

	test('without the tool, handlers on PATH starts, in the module', async () => {
		const probe = fake(['/app/go.mod'], [], '/usr/local/bin/handlers');
		const res = await resolve('/app/admin/a.go', undefined, probe);
		assert.deepStrictEqual(res.kind === 'start' && [res.command, res.args, res.cwd], [
			'/usr/local/bin/handlers',
			['lsp'],
			path.resolve('/app'),
		]);
	});

	test('the module tool wins over PATH', async () => {
		const probe = fake(['/app/go.mod'], ['/app'], '/usr/local/bin/handlers');
		const res = await resolve('/app/admin/a.go', undefined, probe);
		assert.strictEqual(res.kind === 'start' && res.command, 'go');
	});

	test('an explicit handlers.command is used as written', async () => {
		const probe = fake(['/zp/go.mod'], []);
		const res = await resolve('/zp/a.go', ['/opt/handlers', 'lsp', '-x'], probe);
		assert.deepStrictEqual(res.kind === 'start' && [res.command, res.args, res.cwd], [
			'/opt/handlers',
			['lsp', '-x'],
			path.resolve('/zp'),
		]);
	});

	test('a file outside any module and nothing on PATH starts nothing', async () => {
		const res = await resolve('/tmp/scratch.go', undefined, fake([], []));
		assert.strictEqual(res.kind, 'none');
		assert.strictEqual(res.kind === 'none' && res.module, undefined);
	});
});
