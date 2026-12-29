import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { copyFileSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import test from 'node:test';

test('bundle checks work in a path with spaces and Cyrillic and still enforce limits', (t) => {
    const root = mkdtempSync(join(tmpdir(), 'Сборка приложения '));
    t.after(() => rmSync(root, { recursive: true, force: true }));
    const script = join(root, 'scripts', 'check-bundle-size.mjs');
    const assets = join(root, 'dist', 'assets');
    mkdirSync(join(root, 'scripts'));
    mkdirSync(assets, { recursive: true });
    copyFileSync('scripts/check-bundle-size.mjs', script);
    for (const prefix of ['StatisticsPage', 'DocumentStatisticsTab', 'DeadlineStatisticsTab', 'SystemStatisticsTab', 'line']) {
        writeFileSync(join(assets, prefix + '-test.js'), 'ok');
    }
    const run = (baseline = '') => spawnSync(process.execPath, [script], {
        cwd: root, encoding: 'utf8', env: { ...process.env, BUNDLE_BASELINE: baseline },
    });
    const pass = run();
    assert.equal(pass.status, 0, pass.stderr);
    const readReport = () => JSON.parse(readFileSync(join(root, 'dist', 'bundle-sizes.json'), 'utf8'));
    assert.equal(readReport().chunks['StatisticsPage-test.js'], 2);

    const baseline = join(root, 'baseline.json');
    assert.notEqual(run(baseline).status, 0);
    const compare = (chunks: Record<string, number>) => {
        writeFileSync(baseline, JSON.stringify({ chunks }));
        return run(baseline);
    };
    writeFileSync(join(assets, 'my-chart-abc_1-23.js'), 'abc');
    assert.match(compare({ 'my-chart-OLDHASH1.js': 2 }).stderr, /exceeds baseline/);
    assert.equal(compare({ 'my-chart-OLDHASH1.js': 4 }).status, 0);
    assert.notEqual(compare({ 'other-OLDHASH1.js': 4 }).status, 0);
    writeFileSync(join(assets, 'my-chart-12345678.js'), 'abc');
    assert.equal(compare({ 'my-chart-OLDHASH1.js': 3, 'my-chart-OLDHASH2.js': 3 }).status, 0);
    assert.match(compare({ 'my-chart-OLDHASH1.js': 5 }).stderr, /exceeds baseline/);

    // The plots runtime can live in column while line is only a small re-export.
    const column = join(assets, 'column-test.js');
    writeFileSync(column, Buffer.alloc(1_600_001));
    assert.equal(run().status, 1);
    assert.equal(readReport().chunks['column-test.js'], 1_600_001);
    writeFileSync(column, Buffer.alloc(1_600_000));
    assert.equal(run().status, 0);

    writeFileSync(join(assets, 'StatisticsPage-test.js'), Buffer.alloc(100_000));
    const fail = run();
    assert.equal(fail.status, 1);
    assert.equal(readReport().chunks['StatisticsPage-test.js'], 100_000);
});
