import ErrorOutlineIcon from '@mui/icons-material/ErrorOutlineOutlined';
import Button from '@mui/material/Button';
import Dialog from '@mui/material/Dialog';
import DialogActions from '@mui/material/DialogActions';
import DialogContent from '@mui/material/DialogContent';
import DialogTitle from '@mui/material/DialogTitle';
import Checkbox from '@mui/material/Checkbox';
import FormControlLabel from '@mui/material/FormControlLabel';
import Radio from '@mui/material/Radio';
import RadioGroup from '@mui/material/RadioGroup';
import TextField from '@mui/material/TextField';
import useMediaQuery from '@mui/material/useMediaQuery';
import { useTheme } from '@mui/material/styles';
import { Suspense, lazy, useState } from 'react';
import { Link } from 'react-router';

import { ApiError } from '../api/client';
import { useCreateToken, useRevokeToken, useTokens } from '../api/hooks';
import type { TokenSecret } from '../api/types';
import { ConfirmDialog } from '../components/ConfirmDialog';
import { Empty, Failure, Loading } from '../components/States';
import { Mono } from '../components/Mono';
import { Notice } from '../components/Notice';
import { PageHeader } from '../components/PageHeader';
import { SecretReveal } from '../components/SecretReveal';
import { CopyButton } from '../components/CopyButton';
import { formatDateTime, formatRelative, toRFC3339End } from '../lib/format';
import { parsePatterns } from '../lib/patterns';

const DateField = lazy(() => import('../lib/dates').then((m) => ({ default: m.DateField })));

function expiryNote(expiresAt: string | null, revokedAt: string | null): { text: string; failed: boolean } {
  if (revokedAt) return { text: `Revoked ${formatDateTime(revokedAt)}`, failed: false };
  if (!expiresAt) return { text: 'Does not expire', failed: false };
  const expired = new Date(expiresAt).getTime() < Date.now();
  return { text: `${expired ? 'Expired' : 'Expires'} ${formatDateTime(expiresAt)}`, failed: expired };
}

type Kind = 'read' | 'write' | 'agent';

export function Tokens() {
  const tokens = useTokens();
  const createToken = useCreateToken();
  const revokeToken = useRevokeToken();

  const [createOpen, setCreateOpen] = useState(false);
  const [name, setName] = useState('');
  const [kind, setKind] = useState<Kind>('read');
  const [address, setAddress] = useState('');
  const [recipients, setRecipients] = useState('');
  const [rate, setRate] = useState('20');
  const [canCreate, setCanCreate] = useState(false);
  const [expiresDay, setExpiresDay] = useState<string | null>(null);
  const [created, setCreated] = useState<TokenSecret | null>(null);
  const [revokeTarget, setRevokeTarget] = useState<{ id: number; name: string } | null>(null);

  const theme = useTheme();
  const fullScreen = useMediaQuery(theme.breakpoints.down('sm'));

  if (tokens.isPending) return <Loading label="Loading the tokens…" />;
  if (tokens.isError) {
    if (tokens.error instanceof ApiError && tokens.error.status === 403) {
      return <Empty title="Sign in as a person to manage tokens">Tokens cannot manage other tokens.</Empty>;
    }
    return <Failure error={tokens.error} onRetry={() => void tokens.refetch()} />;
  }

  const active = tokens.data.filter((t) => !t.revoked_at);
  const revoked = tokens.data.filter((t) => t.revoked_at);

  const closeCreate = () => {
    setCreateOpen(false);
    setName('');
    setKind('read');
    setAddress('');
    setRecipients('');
    setRate('20');
    setCanCreate(false);
    setExpiresDay(null);
    setCreated(null);
    createToken.reset();
  };

  const error = createToken.error instanceof ApiError ? createToken.error : undefined;
  const nameTaken = error?.status === 409;
  // The server also answers for the login behind an agent's address.
  const field = error?.field === 'allowed_recipients' ? 'recipients' : error?.field;
  const fieldError = (name: string) => (field === name ? error?.message : undefined);
  const shownAtField = nameTaken || ['name', 'address', 'recipients', 'rate_per_hour'].includes(field ?? '');

  const create = () => createToken.mutate(
    {
      name,
      scope: kind === 'write' ? 'write' : 'read',
      expires_at: expiresDay ? toRFC3339End(expiresDay) : null,
      can_create_tokens: kind !== 'write' && canCreate,
      ...(kind === 'agent' && { email: { address: address.trim(), recipients: parsePatterns(recipients), rate_per_hour: Number(rate) || 0 } }),
    },
    { onSuccess: setCreated },
  );

  return (
    <div>
      <PageHeader
        title="API tokens"
        description="Let a script, a dashboard or an AI assistant in without signing in. Every call made with a token is written to the audit log."
        action={<Button variant="contained" onClick={() => setCreateOpen(true)}>New token</Button>}
      />

      {tokens.data.length === 0 ? (
        <Empty title="No API tokens">Create one when a script needs to read the logs or manage logins.</Empty>
      ) : (
        <ul className="border-t border-hairline">
          {active.map((t) => {
            const expiry = expiryNote(t.expires_at, t.revoked_at);
            return (
              <li key={t.id} className="flex items-start justify-between gap-3 border-b border-hairline py-3">
                <div>
                  <p className="font-semibold">{t.name}</p>
                  <p className="text-sm text-ink2">
                    {t.scope === 'write' ? 'Read and change' : 'Read only'} · ends in <Mono>{t.hint}</Mono>
                  </p>
                  {(t.credential_id !== null || t.can_create_tokens) && (
                    <p className="text-sm text-ink2">
                      {t.credential_id !== null && (
                        <Link className="mr-3 inline-flex min-h-11 items-center text-accent underline underline-offset-2" to={`/logins/${t.credential_id}`}>Sends email, see its login</Link>
                      )}
                      {t.can_create_tokens && 'Can create read-only tokens'}
                    </p>
                  )}
                  <p className="text-sm text-ink2">Created {formatDateTime(t.created_at)} by {t.created_by}</p>
                  <p className="text-sm text-ink2">Last used {formatRelative(t.last_used_at)}{t.last_used_ip ? ` from ${t.last_used_ip}` : ''}</p>
                  <p className={`text-sm ${expiry.failed ? 'text-failed' : 'text-ink2'}`}>
                    {expiry.failed && <ErrorOutlineIcon sx={{ fontSize: 14 }} aria-hidden />} {expiry.text}
                  </p>
                </div>
                <Button variant="outlined" color="error" onClick={() => setRevokeTarget({ id: t.id, name: t.name })}>Revoke</Button>
              </li>
            );
          })}
          {revoked.length > 0 && (
            <>
              <li className="border-b border-hairline py-3"><h2 className="text-lg font-semibold">Revoked</h2></li>
              {revoked.map((t) => {
                const expiry = expiryNote(t.expires_at, t.revoked_at);
                return (
                  <li key={t.id} className="border-b border-hairline py-3 text-ink2">
                    <p className="font-semibold">{t.name}</p>
                    <p className="text-sm">{expiry.text}</p>
                  </li>
                );
              })}
            </>
          )}
        </ul>
      )}

      <Dialog open={createOpen} onClose={closeCreate} fullWidth maxWidth="xs" fullScreen={fullScreen}>
        <DialogTitle>New token</DialogTitle>
        <DialogContent>
          {created ? (
            <SecretReveal title={`Token for ${created.token.name}`} secret={created.secret} copyLabel="Copy token" doneLabel="Done" onDone={closeCreate}>
              <pre className="mt-3 overflow-x-auto whitespace-pre border border-hairline bg-sunken p-4 text-sm font-mono">
                {`curl -H "Authorization: Bearer ***" ${window.location.origin}/api/v1/messages?limit=5`}
              </pre>
              <div className="mt-2">
                <CopyButton value={`curl -H "Authorization: Bearer ***" ${window.location.origin}/api/v1/messages?limit=5`} label="Copy example" />
              </div>
              <p className="mt-3"><Link className="inline-flex min-h-11 items-center text-accent underline underline-offset-2" to="/docs">API docs</Link>
                <Link className="ml-6 inline-flex min-h-11 items-center text-accent underline underline-offset-2" to="/mcp-docs">MCP docs</Link></p>
            </SecretReveal>
          ) : (
            <div className="flex flex-col gap-4">
              <TextField
                label="Name"
                value={name}
                onChange={(e) => setName(e.target.value)}
                helperText={nameTaken ? 'A token with this name already exists.' : fieldError('name') ?? 'What will use it, for example grafana.'}
                error={nameTaken || !!fieldError('name')}
              />
              <RadioGroup value={kind} onChange={(e) => setKind(e.target.value as Kind)} aria-label="Access">
                <FormControlLabel value="read" control={<Radio />} label="Read only: overview, logins, messages, audit" />
                <FormControlLabel value="write" control={<Radio />} label="Read and change: also create, change and delete logins" />
                <FormControlLabel value="agent" control={<Radio />} label="AI agent with its own email address: read only, and sends email" />
              </RadioGroup>
              {kind === 'agent' && (
                <>
                  <TextField
                    label="Email address"
                    type="email"
                    value={address}
                    onChange={(e) => setAddress(e.target.value)}
                    error={!!fieldError('address')}
                    helperText={fieldError('address') ?? 'The agent always sends from it. Your mail server must allow it. A login with this name is created.'}
                    autoComplete="off"
                  />
                  <TextField
                    label="May write to"
                    value={recipients}
                    onChange={(e) => setRecipients(e.target.value)}
                    multiline
                    minRows={2}
                    error={!!fieldError('recipients')}
                    helperText={fieldError('recipients') ?? 'One per line: an address or a domain (@example.com). A * allows anyone, which lets a tricked agent send your data to strangers.'}
                  />
                  <TextField
                    label="Emails per hour"
                    type="number"
                    value={rate}
                    onChange={(e) => setRate(e.target.value)}
                    error={!!fieldError('rate_per_hour')}
                    helperText={fieldError('rate_per_hour')}
                    slotProps={{ htmlInput: { min: 1, inputMode: 'numeric' } }}
                  />
                </>
              )}
              {kind !== 'write' && (
                <FormControlLabel
                  control={<Checkbox checked={canCreate} onChange={(e) => setCanCreate(e.target.checked)} />}
                  label="An AI assistant may use it to create read-only tokens that expire within 24 hours"
                />
              )}
              <Suspense fallback={null}>
                <DateField label="Expires" value={expiresDay} onChange={setExpiresDay} />
              </Suspense>
              <p className="text-sm text-ink2">Leave empty for a token that does not expire.</p>
              {error && !shownAtField && <Notice kind="error">{error.message}</Notice>}
            </div>
          )}
        </DialogContent>
        {!created && (
          <DialogActions>
            <Button variant="text" onClick={closeCreate}>Cancel</Button>
            <Button
              variant="contained"
              loading={createToken.isPending}
              onClick={create}
            >
              Create token
            </Button>
          </DialogActions>
        )}
      </Dialog>

      <ConfirmDialog
        open={revokeTarget !== null}
        title={`Revoke ${revokeTarget?.name}?`}
        confirmLabel="Revoke token"
        destructive
        busy={revokeToken.isPending}
        onClose={() => setRevokeTarget(null)}
        onConfirm={() => {
          if (revokeTarget) revokeToken.mutate(revokeTarget.id, { onSuccess: () => setRevokeTarget(null) });
        }}
      >
        Anything using this token, or a token it created, will be refused at once.
      </ConfirmDialog>
    </div>
  );
}
