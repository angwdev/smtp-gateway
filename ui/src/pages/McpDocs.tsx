import Button from '@mui/material/Button';
import { Link } from 'react-router';

import { useMcpTools, useOverview } from '../api/hooks';
import type { McpAccess, McpTool } from '../api/types';
import { CodeBlock } from '../components/CodeBlock';
import { DisclosureRow } from '../components/DisclosureRow';
import { Facts } from '../components/Facts';
import { FieldList } from '../components/FieldList';
import { Mono } from '../components/Mono';
import { PageHeader } from '../components/PageHeader';
import { Section } from '../components/Section';
import { Failure, Loading } from '../components/States';
import { toolFields } from '../lib/openapi';

const config = (server: object) => JSON.stringify({ mcpServers: { 'smtp-gateway': { type: 'http', ...server } } }, null, 2);

const GROUPS: { access: McpAccess; title: string; description: string }[] = [
  { access: 'read', title: 'Look things up', description: 'Every token and every signed-in account has these.' },
  { access: 'write', title: 'Change the gateway', description: 'Only with a token that can read and change, or an account that is allowed to.' },
  { access: 'send_email', title: 'Send email', description: 'Only with the token of an AI agent that has its own address. It cannot use another address or go over its limits.' },
  { access: 'create_tokens', title: 'Create tokens', description: 'Only with a token that was allowed to when you created it.' },
];

function ToolRow({ tool }: { tool: McpTool }) {
  const fields = toolFields(tool.input_schema);
  return (
    <DisclosureRow title={tool.title} detail={<Mono>{tool.name}</Mono>}>
      <p className="max-w-prose">{tool.description}</p>
      {fields.length > 0 ? <FieldList title="Input" fields={fields} showRequired /> : <p className="text-sm text-ink2">It takes no input.</p>}
    </DisclosureRow>
  );
}

export function McpDocs() {
  const overview = useOverview();
  const tools = useMcpTools();
  const url = `${window.location.origin}/mcp`;

  if (overview.isPending || tools.isPending) return <Loading label="Loading the MCP docs…" />;
  if (overview.isError) return <Failure error={overview.error} onRetry={() => void overview.refetch()} />;
  if (tools.isError) return <Failure error={tools.error} onRetry={() => void tools.refetch()} />;
  const { auth, oauth_scope: oauthScope } = overview.data.mcp;
  const oauth = auth.includes('oauth');
  const token = auth.includes('token');

  return (
    <div>
      <PageHeader
        title="MCP docs"
        description="Let an AI assistant look things up here, or give an AI agent its own email address."
        action={<Button component={Link} to="/tokens" variant="outlined">Manage tokens</Button>}
      />

      <Section title="Connect an assistant">
        {!oauth && !token ? (
          <p className="max-w-prose text-ink2">MCP is turned off. Set <Mono>MCP_AUTH</Mono> on the gateway to turn it on.</p>
        ) : (
          <>
            <Facts
              items={[
                { label: 'Address', value: <Mono>{url}</Mono> },
                { label: 'Transport', value: 'Streamable HTTP' },
                { label: 'Sign-in', value: [token && 'API token', oauth && `your account (${oauthScope === 'write' ? 'read and change' : 'read only'})`].filter(Boolean).join(' or ').replace(/^y/, 'Y') },
              ]}
            />
            <p className="mt-4 max-w-prose text-ink2">Setting names differ a little between apps; these are the most common forms.</p>
            <h3 className="mt-6 font-semibold">Use an API token</h3>
            {token ? (
              <>
                <p className="mt-1 max-w-prose text-ink2">For apps that let you set a header.</p>
                <CodeBlock code={config({ url, headers: { Authorization: 'Bearer YOUR_TOKEN' } })} label="MCP configuration with a token" copyLabel="Copy configuration" />
              </>
            ) : (
              <p className="mt-1 max-w-prose text-ink2">Turned off on this gateway. To turn it on, add <Mono>token</Mono> to <Mono>MCP_AUTH</Mono>.</p>
            )}
            <h3 className="mt-6 font-semibold">Sign in with your account (OAuth)</h3>
            <p className="mt-1 max-w-prose text-ink2">
              For apps that open a sign-in page, such as Claude and ChatGPT. It is the same sign-in as this panel, for the same people.
            </p>
            {oauth ? (
              <>
                <p className="mt-1 max-w-prose text-ink2">If the app asks for a client ID, use the one registered for it at your identity provider.</p>
                <CodeBlock code={config({ url })} label="MCP configuration with your account" copyLabel="Copy configuration" />
              </>
            ) : (
              <p className="mt-1 max-w-prose text-ink2">
                Turned off on this gateway. To turn it on, register the app at your identity provider and add <Mono>oauth</Mono> to <Mono>MCP_AUTH</Mono>.{' '}
                <a className="text-accent underline underline-offset-2" href="https://github.com/angwdev/smtp-gateway#oauth-sign-in">Setup steps</a>
              </p>
            )}
          </>
        )}
      </Section>

      {token && (
        <Section title="Give an agent an email address">
          <ol className="max-w-prose list-decimal space-y-2 pl-5">
            <li>Under <Link className="text-accent underline underline-offset-2" to="/tokens">API tokens</Link>, create a token and choose “AI agent with its own email address”.</li>
            <li>Enter its address, who it may write to and how many emails per hour. Your mail server must allow the gateway to send from that address.</li>
            <li>Put the token in the configuration above.</li>
          </ol>
          <p className="mt-4 max-w-prose text-ink2">
            What it sends is listed under Messages. To stop it, turn off its login or revoke its token. It can send, but not read replies.
          </p>
        </Section>
      )}

      <Section title="What the assistant sees">
        <p className="max-w-prose text-ink2">
          Passwords are never sent to it. Addresses, subjects and headers of the messages it looks up are, and so reach the company that runs the model.
          Outsiders write some of that text and may try to give the assistant orders, so allow only what it needs.
        </p>
      </Section>

      {GROUPS.map((group) => (
        <Section key={group.access} title={group.title}>
          <p className="mb-3 max-w-prose text-ink2">{group.description}</p>
          <ul className="border-t border-hairline">
            {tools.data.filter((t) => t.access === group.access).map((t) => <ToolRow key={t.name} tool={t} />)}
          </ul>
        </Section>
      ))}
    </div>
  );
}
