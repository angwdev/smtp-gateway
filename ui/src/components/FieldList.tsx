import type { Field } from '../lib/openapi';
import { Mono } from './Mono';

export function FieldList({ title, fields, showRequired = false }: { title: string; fields: Field[]; showRequired?: boolean }) {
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
