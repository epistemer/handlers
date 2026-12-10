import { defineConfig } from '@vscode/test-cli';

// VSCODE_TEST_PATH runs the tests in an installed VS Code instead of a
// downloaded one (CI downloads).
const installed = process.env.VSCODE_TEST_PATH ? { useInstallation: { fromPath: process.env.VSCODE_TEST_PATH } } : {};

export default defineConfig([
	{
		label: 'fixture',
		files: 'out/test/**/*.test.js',
		workspaceFolder: './test-fixture',
		...installed,
	},
	{
		// A module that declares the handlers tool, on default settings.
		label: 'start',
		files: 'out/test-start/**/*.test.js',
		workspaceFolder: '../../examples/shop',
		mocha: { timeout: 240000 },
		...installed,
	},
]);
