import { mkdirSync, readdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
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
// Vite appends an eight-character URL-safe hash. Compare the total size
// when several output files share a logical name, regardless of file order.
function groupChunks(chunks) {
  const groups = new Map();
  for (const [file, bytes] of Object.entries(chunks)) {
    if (!Number.isSafeInteger(bytes) || bytes < 0) throw new Error(`Invalid bundle size for ${file}`);
    const name = file.replace(/-[A-Za-z0-9_-]{8}\.js$/, '.js');
    groups.set(name, (groups.get(name) ?? 0) + bytes);
  }
  return groups;
}

const baselinePath = process.env.BUNDLE_BASELINE;
if (baselinePath) {
  const baseline = JSON.parse(readFileSync(baselinePath, 'utf8'));
  const previous = groupChunks(baseline.chunks);
  let compared = 0;
  for (const [name, size] of groupChunks(chunkSizes)) {
    if (!previous.has(name)) continue;
    compared++;
    const limit = previous.get(name);
    if (size > limit) {
      console.error(`${name}: ${size} bytes exceeds baseline ${limit} bytes`);
      failed = true;
    }
  }
  if (!compared) throw new Error('No matching chunks in BUNDLE_BASELINE');
}
mkdirSync(reportDir, { recursive: true });
writeFileSync(new URL('bundle-sizes.json', reportDir), `${JSON.stringify({ chunks: chunkSizes }, null, 2)}\n`);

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
