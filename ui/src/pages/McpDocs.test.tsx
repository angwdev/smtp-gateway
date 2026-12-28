import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';

import tools from '../test/mcp-tools.json';
import { renderApp } from '../test/render';

const SESSION = { auth: 'session', user: { email: 'ana@example.com', name: 'Ana Gomez' }, scope: 'write', expires_at: null };
const routes = (auth: string[], oauth_scope = 'read') => ({
  'GET /session': [200, SESSION], 'GET /mcp/tools': [200, tools], 'GET /overview': [200, { mcp: { auth, oauth_scope } }],
}) as Record<string, [number, unknown]>;

describe('MCP docs', () => {
  it('lists every tool under the access it needs', async () => {
    renderApp('/mcp-docs', routes(['token']));
    expect(await screen.findByRole('heading', { level: 1, name: 'MCP docs' })).toBeInTheDocument();
    for (const tool of tools.items) expect(screen.getByRole('button', { name: new RegExp(`${tool.name}$`) })).toBeInTheDocument();
    const email = screen.getByRole('region', { name: 'Send email' });
    expect(within(email).getAllByRole('button')).toHaveLength(2);
  });

  it('opens a tool with its input', async () => {
    renderApp('/mcp-docs', routes(['token']));
    await userEvent.click(await screen.findByRole('button', { name: /send_email$/ }));
    expect(screen.getAllByText('list of text, required')).toHaveLength(1);
    expect(screen.getByText('list of text')).toBeInTheDocument();
    await userEvent.click(screen.getByRole('button', { name: /get_my_email$/ }));
    expect(screen.getByText('It takes no input.')).toBeInTheDocument();
  });

  it('says how to turn on a sign-in method that is off', async () => {
    renderApp('/mcp-docs', routes(['token']));
    expect(await screen.findByRole('region', { name: 'MCP configuration with a token' })).toHaveTextContent('Authorization');
    expect(screen.getByRole('heading', { name: 'Sign in with your account (OAuth)' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Setup steps' })).toHaveAttribute('href', expect.stringContaining('#oauth-sign-in'));
    expect(screen.queryByRole('region', { name: 'MCP configuration with your account' })).not.toBeInTheDocument();
  });

  it('does the same when only the account sign-in is on', async () => {
    renderApp('/mcp-docs', routes(['oauth']));
    expect(await screen.findByRole('region', { name: 'MCP configuration with your account' })).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: 'MCP configuration with a token' })).not.toBeInTheDocument();
    expect(screen.getByText(/Turned off on this gateway/)).toHaveTextContent('add token to MCP_AUTH');
  });

  it('shows the account sign-in next to the token', async () => {
    renderApp('/mcp-docs', routes(['token', 'oauth'], 'write'));
    expect(await screen.findByRole('region', { name: 'MCP configuration with your account' })).not.toHaveTextContent('Authorization');
    expect(screen.getByText('API token or your account (read and change)')).toBeInTheDocument();
  });

  it('says so when MCP is turned off', async () => {
    renderApp('/mcp-docs', routes([]));
    expect(await screen.findByText(/MCP is turned off/)).toBeInTheDocument();
    expect(screen.queryByText('Give an agent an email address')).not.toBeInTheDocument();
  });
});
