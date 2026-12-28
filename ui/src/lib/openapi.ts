// The part of OpenAPI 3.1 that api/openapi.yaml uses, and the helpers that
// turn it into rows for the API docs page.
export interface Schema {
  $ref?: string;
  type?: string | string[];
  format?: string;
  enum?: string[];
  description?: string;
  default?: unknown;
  examples?: unknown[];
  properties?: Record<string, Schema>;
  required?: string[];
  items?: Schema;
  allOf?: Schema[];
  anyOf?: Schema[];
  additionalProperties?: Schema | boolean;
}
interface Ref { $ref?: string }
interface Content { content?: { 'application/json'?: { schema: Schema } } }
export interface Parameter { name: string; in: string; description?: string; required?: boolean; schema: Schema }
export interface Response extends Content { description: string }
export interface Operation {
  operationId: string;
  tags: string[];
  summary: string;
  description?: string;
  'x-scope'?: 'read' | 'write' | 'session';
  parameters?: (Parameter & Ref)[];
  requestBody?: Content;
  responses: Record<string, Response & Ref>;
}
type Method = 'get' | 'post' | 'patch' | 'delete';
export type PathItem = Partial<Record<Method, Operation>> & { parameters?: (Parameter & Ref)[] };
export interface OpenApiDoc {
  tags: { name: string; description: string }[];
  paths: Record<string, PathItem>;
  components: Record<string, Record<string, unknown>>;
}

export interface Endpoint { method: Method; path: string; op: Operation; parameters: Parameter[] }
export interface Field { name: string; type: string; required: boolean; description: string }

const METHODS: Method[] = ['get', 'post', 'patch', 'delete'];

export function resolve<T extends Ref>(doc: OpenApiDoc, node: T): T {
  if (!node.$ref) return node;
  const [, , kind = '', name = ''] = node.$ref.split('/');
  const target = doc.components[kind]?.[name] as T | undefined;
  if (!target) throw new Error(`openapi: ${node.$ref} does not exist`);
  return resolve(doc, target);
}

export function endpointsOf(doc: OpenApiDoc, tag: string): Endpoint[] {
  return Object.entries(doc.paths).flatMap(([path, item]) =>
    METHODS.flatMap((method) => {
      const op = item[method];
      if (!op?.tags.includes(tag)) return [];
      const parameters = [...(item.parameters ?? []), ...(op.parameters ?? [])].map((p) => resolve(doc, p));
      return [{ method, path, op, parameters }];
    }),
  );
}

// Follows $ref, merges allOf and unwraps "anyOf: [X, null]".
function flatten(doc: OpenApiDoc, node: Schema): { schema: Schema; nullable: boolean } {
  const schema = resolve(doc, node);
  if (schema.anyOf?.[0]) {
    return { schema: { ...flatten(doc, schema.anyOf[0]).schema, description: schema.description }, nullable: true };
  }
  if (schema.allOf) {
    const parts = schema.allOf.map((part) => flatten(doc, part).schema);
    return {
      schema: {
        type: 'object',
        properties: Object.assign({}, ...parts.map((p) => p.properties)) as Record<string, Schema>,
        required: parts.flatMap((p) => p.required ?? []),
      },
      nullable: false,
    };
  }
  return { schema, nullable: Array.isArray(schema.type) && schema.type.includes('null') };
}

export function typeName(schema: Schema): string {
  if (schema.enum) return schema.enum.join(', ');
  const type = Array.isArray(schema.type) ? schema.type.find((t) => t !== 'null') : schema.type;
  if (schema.format === 'date-time') return 'time';
  return { string: 'text', integer: 'number', boolean: 'true or false', array: 'list', object: 'object' }[type ?? ''] ?? 'any';
}

// One row per value, nested ones with their full path: items[].subject.
export function fieldsOf(doc: OpenApiDoc, node: Schema, prefix = ''): Field[] {
  const { schema } = flatten(doc, node);
  return Object.entries(schema.properties ?? {}).flatMap(([key, child]) => {
    const name = prefix + key;
    const { schema: value, nullable } = flatten(doc, child);
    const isList = value.items !== undefined;
    const inner = value.items ? flatten(doc, value.items).schema : value;
    const row: Field = {
      name,
      type: (isList ? `list of ${typeName(inner)}` : typeName(inner)) + (nullable ? ' or null' : ''),
      required: schema.required?.includes(key) ?? false,
      description: value.description ?? '',
    };
    if (!inner.properties) return [row];
    return [row, ...fieldsOf(doc, inner, `${name}${isList ? '[]' : ''}.`)];
  });
}

// The arguments of an MCP tool. Its schema stands alone, and calls a list
// that may be left out "or null", which says nothing to a reader.
export function toolFields(schema: Schema): Field[] {
  return fieldsOf({ tags: [], paths: {}, components: {} }, schema).map((f) => ({ ...f, type: f.type.replace(/ or null$/, '') }));
}

export const jsonSchema = (content: Content | undefined): Schema | undefined => content?.content?.['application/json']?.schema;

function exampleBody(doc: OpenApiDoc, node: Schema): Record<string, unknown> {
  const { schema } = flatten(doc, node);
  const body: Record<string, unknown> = {};
  for (const [name, child] of Object.entries(schema.properties ?? {})) {
    const value = flatten(doc, child).schema;
    const example = value.examples?.[0] ?? (schema.required?.includes(name) ? value.enum?.[0] : undefined);
    if (example !== undefined) body[name] = example;
  }
  return body;
}

// A command that runs as it is once SGW_TOKEN is set (and the id is real).
export function curlExample(doc: OpenApiDoc, { method, path, op }: Endpoint, baseUrl: string): string {
  const parts = ['curl'];
  if (method !== 'get') parts.push(`-X ${method.toUpperCase()}`);
  if (op['x-scope']) parts.push('-H "Authorization: Bearer $SGW_TOKEN"');
  const body = jsonSchema(op.requestBody);
  if (body) parts.push('-H "Content-Type: application/json"', `-d '${JSON.stringify(exampleBody(doc, body))}'`);
  parts.push(`"${baseUrl}${path.replace('{id}', '1')}"`);
  return parts.join(' \\\n  ');
}
