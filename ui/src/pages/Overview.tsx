import ErrorOutlineIcon from '@mui/icons-material/ErrorOutlineOutlined';
import WarningAmberIcon from '@mui/icons-material/WarningAmberOutlined';
import Button from '@mui/material/Button';
import { Link } from 'react-router';

import { useOverview, useRenewCertificate, useTestUpstream } from '../api/hooks';
import { ApiError } from '../api/client';
import { CopyButton } from '../components/CopyButton';
import { Empty, Failure, Loading } from '../components/States';
import { Facts } from '../components/Facts';
import { HourBars } from '../components/HourBars';
import { Mono } from '../components/Mono';
import { Notice } from '../components/Notice';
import { PageHeader } from '../components/PageHeader';
import { Section } from '../components/Section';
import { StatusMark } from '../components/StatusMark';
import { portFacts } from '../lib/clientSettings';
import { formatDate, formatDaysLeft } from '../lib/format';
import type { MessageStatus, Overview as OverviewData } from '../api/types';

const TLS_WORD: Record<string, string> = { starttls: 'STARTTLS', tls: 'TLS', none: 'None' };
const RESULTS: MessageStatus[] = ['sent', 'rejected', 'failed'];

function CountCell({ status, count }: { status: MessageStatus; count: number }) {
  const colorClass = count > 0 ? { sent: 'text-sent', failed: 'text-failed', rejected: 'text-rejected' }[status] : 'text-ink';
  return (
    <Link
      to={`/messages?status=${status}`}
      aria-label={`${count} ${status} in the last 24 hours, show them`}
      className="flex flex-col gap-1 py-4 pl-3 first:pl-0 sm:pl-6"
    >
      <span className={`text-3xl font-bold tabular-nums ${colorClass}`}>{count.toLocaleString('en-US')}</span>
      <StatusMark status={status} />
    </Link>
  );
}

// The icon marks a date that needs attention; days_left decides, because the
// certificate's own level is also raised for reasons other than its age.
function Expiry({ certificate: cert }: { certificate: OverviewData['certificate'] }) {
  if (!cert.not_after) return 'Unknown';
  const Icon = cert.days_left < 3 ? ErrorOutlineIcon : cert.days_left < 14 ? WarningAmberIcon : null;
  return (
    <span className="inline-flex items-center gap-1.5">
      {Icon && <Icon sx={{ fontSize: 18 }} aria-hidden />}
      {formatDate(cert.not_after)}, {formatDaysLeft(cert.days_left)}
    </span>
  );
}

// Every section has the same shape: a heading with one action at its right,
// facts below, and what the action answered under the facts.
export function Overview() {
  const overview = useOverview();
  const testUpstream = useTestUpstream();
  const renewCertificate = useRenewCertificate();

  if (overview.isPending) return <Loading label="Loading the overview…" />;
  if (overview.isError) return <Failure error={overview.error} onRetry={() => void overview.refetch()} />;
  const { counts_24h: counts, series, credentials, upstream, certificate: cert, client_settings: settings, version } = overview.data;

  return (
    <div>
      <PageHeader title="Overview" />

      <Section title="Last 24 hours" action={<Button component={Link} to="/messages" variant="outlined">View messages</Button>}>
        <div className="grid grid-cols-3 divide-x divide-hairline border-y border-hairline">
          {RESULTS.map((status) => <CountCell key={status} status={status} count={counts[status]} />)}
        </div>
        <div className="pt-6">
          <HourBars series={series} />
        </div>
      </Section>

      {credentials.total === 0 && (
        <Section title="Logins">
          <Empty title="Create the first login" action={<Button component={Link} to="/logins/new" variant="contained">New login</Button>}>
            Each app or device gets its own username and password. Mail is forwarded through your upstream account.
          </Empty>
        </Section>
      )}

      <div className="lg:grid lg:grid-cols-2 lg:gap-x-12">
        <Section title="Mail app settings" action={<CopyButton value={settings.hostname} label="Copy server" />}>
          <Facts
            items={[
              { label: 'Server', value: <Mono>{settings.hostname}</Mono> },
              ...portFacts(settings),
              { label: 'Sign-in', value: 'One login per app' },
            ]}
          />
        </Section>

        {credentials.total > 0 && (
          <Section title="Logins" action={<Button component={Link} to="/logins" variant="outlined">Manage logins</Button>}>
            <Facts
              items={[
                { label: 'Turned on', value: credentials.active },
                { label: 'Turned off', value: credentials.total - credentials.active },
              ]}
            />
          </Section>
        )}

        <Section
          title="Upstream server"
          action={
            <Button variant="outlined" loading={testUpstream.isPending} onClick={() => testUpstream.mutate()}>
              Test connection
            </Button>
          }
        >
          <Facts
            items={[
              { label: 'Server', value: <Mono>{upstream.addr}</Mono> },
              { label: 'Encryption', value: TLS_WORD[upstream.tls] ?? upstream.tls },
              { label: 'Username', value: upstream.username ? <Mono>{upstream.username}</Mono> : 'None' },
              ...(upstream.envelope_from ? [{ label: 'Envelope sender', value: <Mono>{upstream.envelope_from}</Mono> }] : []),
            ]}
          />
          {testUpstream.data && (
            <Notice kind={testUpstream.data.ok ? 'success' : 'error'} className="mt-3">{testUpstream.data.message}</Notice>
          )}
          {testUpstream.isError && (
            <Notice kind="error" className="mt-3">
              {testUpstream.error instanceof ApiError ? testUpstream.error.message : 'Something went wrong on the gateway.'}
            </Notice>
          )}
        </Section>

        <Section
          title="Certificate"
          action={cert.acme && (
            <Button variant="outlined" disabled={cert.acme.renewing} onClick={() => renewCertificate.mutate()}>
              {cert.acme.renewing ? 'Renewing…' : 'Renew now'}
            </Button>
          )}
        >
          <Facts
            items={[
              { label: 'Issued by', value: cert.label },
              { label: 'Names', value: <Mono>{cert.names.join(', ')}</Mono> },
              { label: 'Expires', value: <Expiry certificate={cert} /> },
              ...(cert.acme
                ? [
                  { label: 'Renewal', value: 'Automatic' },
                  ...(cert.acme.next_check ? [{ label: 'Next check', value: formatDate(cert.acme.next_check) }] : []),
                ]
                : []),
            ]}
          />
          {cert.acme?.last_error && <Notice kind="error" className="mt-3">{cert.acme.last_error}</Notice>}
          {renewCertificate.isSuccess && (
            <Notice kind="info" className="mt-3">Renewal started. This can take a few minutes.</Notice>
          )}
          {renewCertificate.isError && <Notice kind="error" className="mt-3">{renewCertificate.error.message}</Notice>}
        </Section>
      </div>

      <p className="pt-6 text-sm text-muted">Version {version}</p>
    </div>
  );
}
