import type { ReactNode } from 'react';

export interface FactItem { label: string; value: ReactNode }

// The list reads its own width, not the window's: label beside value when
// there is room for both, label over value in a narrow column or on a phone.
export function Facts({ items }: { items: FactItem[] }) {
  return (
    <dl className="@container">
      {items.map((item, index) => (
        <div key={index} className="grid gap-1 border-b border-hairline py-3 @sm:grid-cols-[10rem_minmax(0,1fr)] @sm:items-baseline @sm:gap-4">
          <dt className="text-sm text-ink2">{item.label}</dt>
          <dd className="m-0 min-w-0">{item.value}</dd>
        </div>
      ))}
    </dl>
  );
}
