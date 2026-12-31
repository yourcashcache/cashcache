const { getDefaultConfig } = require('expo/metro-config');
const path = require('path');

const projectRoot = __dirname;
const monorepoRoot = path.resolve(projectRoot, '..');

const config = getDefaultConfig(projectRoot);

// Watch workspace root so changes in packages/core are picked up immediately
config.watchFolders = [monorepoRoot];

// Resolve packages from both mobile/node_modules and root workspace node_modules
config.resolver.nodeModulesPaths = [
  path.resolve(projectRoot, 'node_modules'),
  path.resolve(monorepoRoot, 'node_modules'),
];

// Keep hierarchical lookup enabled for npm workspaces hoisting
config.resolver.disableHierarchicalLookup = false;

module.exports = config;
