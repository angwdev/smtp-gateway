import { describe, expect, it } from 'vitest';

import { realSpec } from '../test/spec';
import { curlExample, endpointsOf, fieldsOf, jsonSchema, resolve, type Endpoint } from './openapi';

const doc = realSpec();
const all = doc.tags.flatMap((tag) => endpointsOf(doc, tag.name));
const find = (id: string): Endpoint => {
  const hit = all.find((e) => e.op.operationId === id);
  if (!hit) throw new Error(`no operation ${id}`);
  return hit;
};

describe('openapi helpers on the real document', () => {
  it('lists every operation under a declared tag', () => {
    const total = Object.values(doc.paths).flatMap((item) => Object.keys(item).filter((k) => k !== 'parameters')).length;
    expect(all).toHaveLength(total);
  });

  it('shows nested values with their full path, merges allOf and marks null', () => {
    const page = fieldsOf(doc, jsonSchema(find('listMessages').op.responses['200']) ?? {});
    expect(page.map((f) => f.name)).toEqual(expect.arrayContaining(['items', 'items[].subject', 'next_before']));
    expect(page.find((f) => f.name === 'items')?.type).toBe('list of object');
    expect(page.find((f) => f.name === 'next_before')?.type).toBe('number or null');

    const detail = fieldsOf(doc, jsonSchema(find('getMessage').op.responses['200']) ?? {});
    expect(detail.map((f) => f.name)).toEqual(expect.arrayContaining(['subject', 'headers[].value']));

    const overview = fieldsOf(doc, jsonSchema(find('getOverview').op.responses['200']) ?? {});
    expect(overview.find((f) => f.name === 'certificate.acme')?.type).toBe('object or null');
    expect(overview.map((f) => f.name)).toContain('certificate.acme.last_error');
  });

  it('puts path parameters shared by the methods on each endpoint', () => {
    expect(find('deleteCredential').parameters.map((p) => p.name)).toEqual(['id']);
  });

  it('writes a curl command with the token, the body and a real path', () => {
    const base = 'https://smtp.example.com/api/v1';
    expect(curlExample(doc, find('getMessage'), base)).toBe(
      'curl \\\n  -H "Authorization: Bearer $SGW_TOKEN" \\\n  "https://smtp.example.com/api/v1/messages/1"',
    );
    const create = curlExample(doc, find('createCredential'), base);
    expect(create).toContain('-X POST');
    expect(create).toContain(`"username":"nextcloud"`);
    expect(curlExample(doc, find('getOpenAPI'), base)).not.toContain('Authorization');
  });

  it('refuses a reference to nothing', () => {
    expect(() => resolve(doc, { $ref: '#/components/schemas/Nope' })).toThrow('does not exist');
  });
});
