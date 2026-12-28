import { CopyButton } from './CopyButton';

// tabIndex: a block that scrolls sideways must be reachable by keyboard.
export function CodeBlock({ code, label, copyLabel }: { code: string; label: string; copyLabel: string }) {
  return (
    <div className="mt-3">
      <pre tabIndex={0} role="region" aria-label={label} className="overflow-x-auto whitespace-pre border border-hairline bg-sunken p-4 font-mono text-sm">{code}</pre>
      <div className="mt-2">
        <CopyButton value={code} label={copyLabel} />
      </div>
    </div>
  );
}
