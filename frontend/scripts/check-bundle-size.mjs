import { existsSync, mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { join } from 'node:path';
import { fileURLToPath } from 'node:url';

const assetsDir = fileURLToPath(new URL('../dist/assets/', import.meta.url));
const budgets = [
  [['StatisticsPage-'], 10_000],
  [['DocumentStatisticsTab-'], 15_000],
  [['DeadlineStatisticsTab-'], 15_000],
  [['SystemStatisticsTab-'], 12_000],
  // The shared plots runtime may move between the line and column chunks.
  [['line-', 'column-'], 1_600_000],
];
const assets = readdirSync(assetsDir).filter((file) => file.endsWith('.js'));
let failed = false;
const chunkSizes = Object.fromEntries(assets.sort().map((file) => [file, statSync(join(assetsDir, file)).size]));
const reportDir = new URL('../dist/', import.meta.url);
mkdirSync(reportDir, { recursive: true });
writeFileSync(new URL('bundle-sizes.json', reportDir), `${JSON.stringify({ chunks: chunkSizes }, null, 2)}\n`);

const baselinePath = process.env.BUNDLE_BASELINE;
if (baselinePath && existsSync(baselinePath)) {
  const baseline = JSON.parse(readFileSync(baselinePath, 'utf8'));
  for (const [chunk, size] of Object.entries(chunkSizes)) {
    if (baseline.chunks?.[chunk] && size > baseline.chunks[chunk]) {
      console.error(`${chunk}: ${size} bytes exceeds baseline ${baseline.chunks[chunk]} bytes`);
      failed = true;
    }
  }
}
for (const [prefixes, limit] of budgets) {
  const matches = assets.filter((file) => prefixes.some((prefix) => file.startsWith(prefix)));
  if (!matches.length) {
    console.error(`Missing bundle chunk with prefix ${prefixes.join(' or ')}`);
    failed = true;
  }
  for (const asset of matches) {
    const size = chunkSizes[asset];
    if (size > limit) {
      console.error(`${asset}: ${size} bytes exceeds ${limit} bytes`);
      failed = true;
    }
  }
}

if (failed) process.exit(1);
