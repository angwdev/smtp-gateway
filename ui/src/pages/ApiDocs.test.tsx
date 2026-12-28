import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';

import { renderApp } from '../test/render';
import { realSpec } from '../test/spec';

const SESSION = { auth: 'session', user: { email: 'ana@example.com', name: 'Ana Gomez' }, scope: 'write', expires_at: null };
const spec = realSpec();
const routes = { 'GET /session': [200, SESSION], 'GET /openapi.json': [200, spec] } as Record<string, [number, unknown]>;

describe('API docs', () => {
  it('shows how to connect a script', async () => {
    renderApp('/docs', routes);
    expect(await screen.findByRole('heading', { level: 1, name: 'API docs' })).toBeInTheDocument();
    expect(screen.getByText('openapi.json')).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Manage tokens' })).toHaveAttribute('href', '/tokens');
  });

  it('opens an endpoint with its access, fields and errors', async () => {
    renderApp('/docs', routes);
    await userEvent.click(await screen.findByRole('button', { name: /Create a login/ }));
    const row = screen.getByRole('button', { name: /Create a login/ }).closest('li') as HTMLElement;
    expect(within(row).getByText('A token that can read and change')).toBeInTheDocument();
    expect(within(row).getByText('text, required')).toBeInTheDocument();
    expect(within(row).getByText('The name is already taken')).toBeInTheDocument();
  });

  it('gives no curl example for what a token cannot do', async () => {
    renderApp('/docs', routes);
    await userEvent.click(await screen.findByRole('button', { name: /Create an API token/ }));
    expect(screen.queryByRole('region', { name: /Example of/ })).not.toBeInTheDocument();
    expect(screen.getByText('A person signed in to the panel, no tokens')).toBeInTheDocument();
  });
});
