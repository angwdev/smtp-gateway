import { execFileSync } from 'node:child_process';
import { resolve } from 'node:path';

import type { OpenApiDoc } from '../lib/openapi';

// The real document, so the docs page is tested and photographed with what
// the server sends. Bun reads YAML; Node, which runs the tests, does not.
export function realSpec(): OpenApiDoc {
  const file = resolve(import.meta.dirname, '../../../api/openapi.yaml');
  const code = `process.stdout.write(JSON.stringify(Bun.YAML.parse(await Bun.file(${JSON.stringify(file)}).text())))`;
  return JSON.parse(execFileSync('bun', ['-e', code], { encoding: 'utf8' })) as OpenApiDoc;
}
