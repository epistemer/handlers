import * as assert from 'assert';
import * as fs from 'fs';
import * as path from 'path';
import * as oniguruma from 'vscode-oniguruma';
import * as textmate from 'vscode-textmate';

// Tokenises Go lines with VS Code's Go grammar and the handlers injection,
// as the editor does, and checks the scopes of each word.

const root = path.join(__dirname, '..', '..');

let grammar: textmate.IGrammar;

suiteSetup(async () => {
	const wasm = fs.readFileSync(path.join(root, 'node_modules', 'vscode-oniguruma', 'release', 'onig.wasm'));
	await oniguruma.loadWASM(wasm.buffer.slice(wasm.byteOffset, wasm.byteOffset + wasm.byteLength));
	const registry = new textmate.Registry({
		onigLib: Promise.resolve({
			createOnigScanner: (sources: string[]) => new oniguruma.OnigScanner(sources),
			createOnigString: (s: string) => new oniguruma.OnigString(s),
		}),
		loadGrammar: async (scope: string) => {
			const file =
				scope === 'source.go'
					? path.join(root, 'test-grammar', 'go.tmLanguage.json')
					: scope === 'h-directives.go'
						? path.join(root, 'syntaxes', 'h-directives-go.tmLanguage.json')
						: undefined;
			return file ? textmate.parseRawGrammar(fs.readFileSync(file, 'utf8'), file) : null;
		},
		getInjections: (scope: string) => (scope === 'source.go' ? ['h-directives.go'] : undefined),
	});
	const g = await registry.loadGrammar('source.go');
	assert.ok(g, 'expected the Go grammar');
	grammar = g;
});

/** The scopes of the token covering the nth occurrence (0-based) of word in line. */
function scopesOf(line: string, word: string, nth = 0): string[] {
	let at = -1;
	for (let i = 0; i <= nth; i++) {
		at = line.indexOf(word, at + 1);
		assert.ok(at >= 0, `"${word}" #${nth} not in ${line}`);
	}
	const { tokens } = grammar.tokenizeLine(line, textmate.INITIAL);
	const tok = tokens.find((t) => t.startIndex <= at && at < t.endIndex);
	assert.ok(tok, `no token at ${at} in ${line}`);
	return tok.scopes;
}

function assertScope(line: string, word: string, prefix: string, nth = 0): void {
	const scopes = scopesOf(line, word, nth);
	assert.ok(
		scopes.some((s) => s.startsWith(prefix)),
		`"${word}" in ${JSON.stringify(line)}: want ${prefix}, got ${scopes.join(' ')}`
	);
}

function assertNotScope(line: string, word: string, prefix: string, nth = 0): void {
	const scopes = scopesOf(line, word, nth);
	assert.ok(
		!scopes.some((s) => s.startsWith(prefix)),
		`"${word}" in ${JSON.stringify(line)}: want no ${prefix}, got ${scopes.join(' ')}`
	);
}

suite('grammar', () => {
	test('from and label are keywords in //h:param', () => {
		const line = '//h:param id from orders.list label Order ID';
		assertScope(line, 'h', 'keyword.other.h-directive');
		assertScope(line, 'param', 'entity.name.tag.h-directive');
		assertScope(line, 'id', 'variable.parameter.h-directive');
		assertScope(line, 'from', 'keyword.other.h-directive.from');
		assertScope(line, 'orders.list', 'entity.name.function.h-directive.route-key');
		assertScope(line, 'label', 'keyword.other.h-directive.label');
		assertScope(line, 'Order ID', 'string.unquoted.h-directive.value');
	});

	test('label alone, and from inside a label stays text', () => {
		assertScope('//h:param id label Order ID', 'label', 'keyword.other.h-directive.label');
		const line = '//h:param id label Shipped from the warehouse';
		assertScope(line, 'label', 'keyword.other.h-directive.label');
		assertNotScope(line, 'from', 'keyword');
		assertScope(line, 'from', 'string.unquoted.h-directive.value');
	});

	test('lines being typed keep their keywords', () => {
		assertScope('//h:param id from', 'from', 'keyword.other.h-directive.from');
		assertScope('//h:param id from orders.list label', 'label', 'keyword.other.h-directive.label');
		assertScope('//h:param', 'param', 'entity.name.tag.h-directive');
		assertScope('//h:perm orders.manage from', 'from', 'keyword.other.h-directive.from');
	});

	test('from is a keyword in //h:perm, and only there after the key', () => {
		const line = '//h:perm orders.manage from adminroutes';
		assertScope(line, 'orders.manage', 'string.unquoted.h-directive.value');
		assertScope(line, 'from', 'keyword.other.h-directive.from');
		assertScope(line, 'adminroutes', 'entity.name.package');
		assertScope('//h:perm orders.manage from adminroutes extra', 'extra', 'invalid.illegal');
		const text = '//h:perm orders.manage Manage orders';
		assertScope(text, 'Manage orders', 'string.unquoted.h-directive.text');
		assertNotScope(text, 'Manage', 'keyword');
	});

	test('the other directives, an indented line, and ordinary comments', () => {
		assertScope('//h:key orders.list', 'key', 'entity.name.tag.h-directive');
		assertScope('//h:key orders.list', 'orders.list', 'string.unquoted.h-directive.value');
		assertScope('//h:body 20MiB', '20MiB', 'string.unquoted.h-directive.value');
		assertScope('\t//h:method GET', 'GET', 'string.unquoted.h-directive.value');
		assertNotScope('// the order from the list', 'from', 'keyword');
		assertScope('// the order from the list', 'from', 'comment.line.double-slash');
	});
});
