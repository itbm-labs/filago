import { installDom, mockFetch, recordingRouter } from './dom-setup.js';
installDom();

import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
const { render, screen, cleanup, fireEvent, waitFor } = await import('@testing-library/react');
const { createFilagoReactApp, FilagoProvider, ResourceIndexPage } = await import('../src/index.js');
const { ordersTable, sharedProps } = await import('./fixtures.js');

function withApp(ui: React.ReactElement) {
  const rec = recordingRouter();
  const registry = createFilagoReactApp({ router: rec.router });
  const view = render(<FilagoProvider registry={registry}>{ui}</FilagoProvider>);
  return { ...view, router: rec };
}

afterEach(() => cleanup());

describe('interactive harness smoke', () => {
  it('renders a ResourceIndexPage table and reacts to sort clicks', async () => {
    const { router } = withApp(
      <ResourceIndexPage filago={sharedProps()} title="Orders" table={ordersTable()} />,
    );
    assert.ok(screen.getByText('INV-1'));
    const sortBtn = screen.getAllByRole('button').find((b) => /order #/i.test(b.textContent ?? ''));
    assert.ok(sortBtn, 'sortable header button exists');
    fireEvent.click(sortBtn);
    await waitFor(() => assert.ok(router.calls.some((c) => /sort=number/.test(c.url))));
  });
});
