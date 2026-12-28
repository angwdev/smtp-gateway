import type { Overview } from '../api/types';
import { CodeBlock } from './CodeBlock';
import { Facts } from './Facts';
import { Mono } from './Mono';
import { Section } from './Section';

const config = (server: object) => JSON.stringify({ mcpServers: { 'smtp-gateway': { type: 'http', ...server } } }, null, 2);

const READ = 'Look up the overview, logins, messages and audit log';
const WRITE = `${READ}, turn a login on or off, test the upstream server`;

// Shows only the sign-in methods the gateway has turned on (MCP_AUTH).
export function McpSection({ settings, url }: { settings: Overview['mcp']; url: string }) {
  const oauth = settings.auth.includes('oauth');
  const token = settings.auth.includes('token');
  if (!oauth && !token) {
    return (
      <Section title="Connect an AI assistant">
        <p className="max-w-prose text-ink2">This is turned off. Set <Mono>MCP_AUTH</Mono> on the gateway to turn it on.</p>
      </Section>
    );
  }
  return (
    <Section title="Connect an AI assistant">
      <Facts
        items={[
          { label: 'MCP address', value: <Mono>{url}</Mono> },
          { label: 'Transport', value: 'Streamable HTTP' },
          ...(oauth ? [{ label: 'Your account', value: settings.oauth_scope === 'write' ? WRITE : READ }] : []),
          ...(token ? [
            { label: 'Read only token', value: READ },
            { label: 'Read and change token', value: WRITE },
          ] : []),
        ]}
      />
      <p className="mt-4 max-w-prose text-ink2">
        Passwords are never sent to the assistant. It does see addresses, subjects and headers of the messages it looks up.
        Setting names differ a little between apps; these are the most common forms.
      </p>
      {oauth && (
        <>
          <h3 className="mt-6 font-semibold">Sign in with your account</h3>
          <p className="mt-1 max-w-prose text-ink2">
            The app opens the same sign-in page as this panel. If it asks for a client ID, use the one registered for it at your identity provider.
          </p>
          <CodeBlock code={config({ url })} label="MCP configuration with your account" copyLabel="Copy configuration" />
        </>
      )}
      {token && (
        <>
          <h3 className="mt-6 font-semibold">Use an API token</h3>
          <p className="mt-1 max-w-prose text-ink2">For apps that let you set a header.</p>
          <CodeBlock code={config({ url, headers: { Authorization: 'Bearer YOUR_TOKEN' } })} label="MCP configuration with a token" copyLabel="Copy configuration" />
        </>
      )}
    </Section>
  );
}
