import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import { useId, useState } from 'react';

import { curlExample, fieldsOf, jsonSchema, resolve, typeName, type Endpoint, type Field, type OpenApiDoc } from '../lib/openapi';
import { CodeBlock } from './CodeBlock';
import { Mono } from './Mono';

const ACCESS = {
  read: 'Any token',
  write: 'A token that can read and change',
  session: 'A person signed in to the panel, no tokens',
  public: 'Anyone, no token needed',
};

function Fields({ title, fields, showRequired = false }: { title: string; fields: Field[]; showRequired?: boolean }) {
  if (fields.length === 0) return null;
  return (
    <div className="mt-4">
      <h3 className="text-sm font-semibold">{title}</h3>
      <dl className="mt-1">
        {fields.map((f) => (
          <div key={f.name} className="grid gap-x-4 border-t border-hairline py-2 text-sm sm:grid-cols-[16rem_minmax(0,1fr)]">
            <dt className="min-w-0"><Mono>{f.name}</Mono></dt>
            <dd className="m-0 min-w-0 text-ink2">
              <span className="text-ink">{f.type}{showRequired && f.required ? ', required' : ''}</span>
              {f.description && <span className="block">{f.description}</span>}
            </dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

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
      <Fields
        title="Parameters"
        showRequired
        fields={parameters.map((p) => ({ name: p.name, type: typeName(p.schema), required: p.required ?? false, description: p.description ?? '' }))}
      />
      {request && <Fields title="Request body" fields={fieldsOf(doc, request)} showRequired />}
      {success && <Fields title={`Answer ${success.status}: ${success.description}`} fields={response ? fieldsOf(doc, response) : []} />}
      <Fields title="Errors" fields={errors.map((e) => ({ name: e.status, type: e.description, required: false, description: '' }))} />
    </>
  );
}

export function EndpointRow({ doc, endpoint, baseUrl }: { doc: OpenApiDoc; endpoint: Endpoint; baseUrl: string }) {
  const [open, setOpen] = useState(false);
  const panelId = useId();
  return (
    <li className="border-b border-hairline">
      <button
        type="button"
        aria-expanded={open}
        aria-controls={panelId}
        onClick={() => setOpen((o) => !o)}
        className="flex min-h-14 w-full items-center gap-3 py-3 text-left lg:min-h-11"
      >
        <span className="grid min-w-0 flex-1 gap-x-4 gap-y-0.5 sm:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
          <span className="font-semibold">{endpoint.op.summary}</span>
          <span className="flex min-w-0 items-baseline gap-2 text-sm text-ink2">
            <span className="w-14 shrink-0 font-mono text-[0.9375em]">{endpoint.method.toUpperCase()}</span>
            <Mono className="min-w-0">{endpoint.path}</Mono>
          </span>
        </span>
        <ExpandMoreIcon sx={{ fontSize: 18, transform: open ? 'rotate(180deg)' : undefined }} aria-hidden />
      </button>
      {open && (
        <div id={panelId} className="mb-3 flex flex-col gap-1 border border-hairline px-4 py-4">
          <Details doc={doc} endpoint={endpoint} baseUrl={baseUrl} />
        </div>
      )}
    </li>
  );
}
