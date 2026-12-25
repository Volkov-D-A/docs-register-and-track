import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readdirSync, rmSync } from 'node:fs';
import { join, resolve } from 'node:path';

const coverage = process.argv.includes('--coverage');
const buildRoot = resolve('.test-build');
const reportDir = resolve('../build/release-evidence/frontend-coverage/utils');
mkdirSync(buildRoot, { recursive: true });
if (coverage) mkdirSync(reportDir, { recursive: true });
const output = mkdtempSync(join(buildRoot, 'utils-'));

function run(args) {
    const child = spawnSync(process.execPath, args, { stdio: 'inherit' });
    if (child.error) throw child.error;
    return child.status ?? 1;
}

try {
    process.exitCode = run(['node_modules/typescript/bin/tsc', '-p', 'tsconfig.test.json', '--outDir', output]);
    if (process.exitCode === 0) {
        const testDir = join(output, 'test');
        const tests = readdirSync(testDir).filter((name) => name.endsWith('.test.js')).map((name) => join(testDir, name));
        if (tests.length === 0) throw new Error('No compiled Node utility tests found');
        const options = coverage ? [
            '--experimental-test-coverage',
            '--test-reporter=spec', '--test-reporter-destination=stdout',
            '--test-reporter=lcov', '--test-reporter-destination=' + join(reportDir, 'lcov.info'),
        ] : [];
        process.exitCode = run(['--enable-source-maps', ...options, '--test', ...tests]);
    }
} finally {
    rmSync(output, { recursive: true, force: true });
}
