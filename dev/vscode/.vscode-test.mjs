import { defineConfig } from '@vscode/test-cli';

export default defineConfig({
	files: 'out/test/**/*.test.js',
	workspaceFolder: './test-fixture',
	// VSCODE_TEST_PATH runs the tests in an installed VS Code instead of a
	// downloaded one (CI downloads).
	...(process.env.VSCODE_TEST_PATH ? { useInstallation: { fromPath: process.env.VSCODE_TEST_PATH } } : {}),
});
