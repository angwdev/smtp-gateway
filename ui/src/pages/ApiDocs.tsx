import Button from '@mui/material/Button';
import { Link } from 'react-router';

import { useApiSpec, useOverview } from '../api/hooks';
import { EndpointRow } from '../components/EndpointRow';
import { Facts } from '../components/Facts';
import { McpSection } from '../components/McpSection';
import { Mono } from '../components/Mono';
import { PageHeader } from '../components/PageHeader';
import { Section } from '../components/Section';
import { Failure, Loading } from '../components/States';
import { endpointsOf } from '../lib/openapi';

export function ApiDocs() {
  const spec = useApiSpec();
  const overview = useOverview();
  const origin = window.location.origin;
  const baseUrl = `${origin}/api/v1`;

  if (spec.isPending) return <Loading label="Loading the API docs…" />;
  if (spec.isError) return <Failure error={spec.error} onRetry={() => void spec.refetch()} />;
  if (overview.isPending) return <Loading label="Loading the API docs…" />;
  if (overview.isError) return <Failure error={overview.error} onRetry={() => void overview.refetch()} />;
  const doc = spec.data;

  return (
    <div>
      <PageHeader
        title="API docs"
        description="Read the logs and manage logins from a script, or give an AI assistant access over MCP."
        action={<Button component={Link} to="/tokens" variant="outlined">Manage tokens</Button>}
      />

      <Section title="Connect a script">
        <Facts
          items={[
            { label: 'Address', value: <Mono>{baseUrl}</Mono> },
            { label: 'Header', value: <Mono>Authorization: Bearer YOUR_TOKEN</Mono> },
            { label: 'Limit', value: '20 requests per second' },
            {
              label: 'OpenAPI file',
              value: (
                <span className="flex flex-wrap gap-x-6">
                  <a className="inline-flex min-h-11 items-center text-accent underline underline-offset-2" href="/api/v1/openapi.json">openapi.json</a>
                  <a className="inline-flex min-h-11 items-center text-accent underline underline-offset-2" href="/api/v1/openapi.yaml">openapi.yaml</a>
                </span>
              ),
            },
          ]}
        />
        <p className="mt-4 max-w-prose text-ink2">The examples below read the token from the variable SGW_TOKEN.</p>
      </Section>

      <McpSection settings={overview.data.mcp} url={`${origin}/mcp`} />

      {doc.tags.map((tag) => (
        <Section key={tag.name} title={tag.name}>
          <p className="mb-3 max-w-prose text-ink2">{tag.description}</p>
          <ul className="border-t border-hairline">
            {endpointsOf(doc, tag.name).map((endpoint) => (
              <EndpointRow key={endpoint.op.operationId} doc={doc} endpoint={endpoint} baseUrl={baseUrl} />
            ))}
          </ul>
        </Section>
      ))}
    </div>
  );
}
