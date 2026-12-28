import ExpandMoreIcon from '@mui/icons-material/ExpandMore';
import { useId, useState, type ReactNode } from 'react';

// A row of a docs list that opens to its details.
export function DisclosureRow({ title, detail, children }: { title: string; detail: ReactNode; children: ReactNode }) {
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
          <span className="font-semibold">{title}</span>
          <span className="flex min-w-0 items-baseline gap-2 text-sm text-ink2">{detail}</span>
        </span>
        <ExpandMoreIcon sx={{ fontSize: 18, transform: open ? 'rotate(180deg)' : undefined }} aria-hidden />
      </button>
      {open && <div id={panelId} className="mb-3 flex flex-col gap-1 border border-hairline px-4 py-4">{children}</div>}
    </li>
  );
}
