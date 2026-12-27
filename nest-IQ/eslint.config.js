const { defineConfig } = require('eslint/config');
const expoConfig = require('eslint-config-expo/flat');

module.exports = defineConfig([
  expoConfig,
  { ignores: ['dist/*', 'src/lib/api-types.ts'] },
  // TypeScript already checks this, and the rule misreads re-exported enums.
  { rules: { 'import/namespace': 'off' } },
  { files: ['**/*.test.{ts,tsx}'], languageOptions: { globals: { jest: 'readonly' } } },
]);
