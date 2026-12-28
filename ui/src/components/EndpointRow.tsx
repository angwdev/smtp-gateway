import { curlExample, fieldsOf, jsonSchema, resolve, typeName, type Endpoint, type OpenApiDoc } from '../lib/openapi';
import { CodeBlock } from './CodeBlock';
import { DisclosureRow } from './DisclosureRow';
import { FieldList } from './FieldList';
import { Mono } from './Mono';

const ACCESS = {
  read: 'Any token',
  write: 'A token that can read and change',
  session: 'A person signed in to the panel, no tokens',
  public: 'Anyone, no token needed',
};

function Details({ doc, endpoint, baseUrl }: { doc: OpenApiDoc; endpoint: Endpoint; baseUrl: string }) {
  const { op, parameters } = endpoint;
  const answers = Object.entries(op.responses).map(([status, r]) => ({ status, ...resolve(doc, r) }));
  const success = answers.find((a) => a.status.startsWith('2'));
  const errors = answers.filter((a) => !a.status.startsWith('2'));
  const request = jsonSchema(op.requestBody);
  const response = jsonSchema(success);
  const scope = op['x-scope'] ?? 'public';
  return (
    <>
      {op.description && <p className="max-w-prose">{op.description}</p>}
      <p className="text-sm text-ink2">Who can call it: <span className="text-ink">{ACCESS[scope]}</span></p>
      {scope !== 'session' && <CodeBlock code={curlExample(doc, endpoint, baseUrl)} label={`Example of ${op.summary}`} copyLabel="Copy example" />}
      <FieldList
        title="Parameters"
        showRequired
        fields={parameters.map((p) => ({ name: p.name, type: typeName(p.schema), required: p.required ?? false, description: p.description ?? '' }))}
      />
      {request && <FieldList title="Request body" fields={fieldsOf(doc, request)} showRequired />}
      {success && <FieldList title={`Answer ${success.status}: ${success.description}`} fields={response ? fieldsOf(doc, response) : []} />}
      <FieldList title="Errors" fields={errors.map((e) => ({ name: e.status, type: e.description, required: false, description: '' }))} />
    </>
  );
}

export function EndpointRow({ doc, endpoint, baseUrl }: { doc: OpenApiDoc; endpoint: Endpoint; baseUrl: string }) {
  return (
    <DisclosureRow
      title={endpoint.op.summary}
      detail={
        <>
          <span className="w-14 shrink-0 font-mono text-[0.9375em]">{endpoint.method.toUpperCase()}</span>
          <Mono className="min-w-0">{endpoint.path}</Mono>
        </>
      }
    >
      <Details doc={doc} endpoint={endpoint} baseUrl={baseUrl} />
    </DisclosureRow>
  );
}
