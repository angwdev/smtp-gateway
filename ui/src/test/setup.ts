process.env.TZ = 'UTC';

import '@testing-library/jest-dom/vitest';
import { configure } from '@testing-library/react';
import { afterEach } from 'vitest';

import { clearAppQueryCache } from '../app/App';

// Pages are loaded lazily, and the first import of one can take longer than
// the default second on a busy machine.
configure({ asyncUtilTimeout: 5000 });

// jsdom does not implement layout, so scrollTo is a no-op; Shell calls it on
// every route change.
window.scrollTo = () => undefined;

// App.tsx keeps one QueryClient for the whole browser session; tests mount
// <App /> repeatedly, so its cache must not leak between cases.
afterEach(() => {
  clearAppQueryCache();
});

