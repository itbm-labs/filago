import { installDom, mockFetch, recordingRouter } from './dom-setup.js';
installDom();

import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import React from 'react';
const { act, render, screen, cleanup, fireEvent, waitFor } = await import('@testing-library/react');
const {
  ActionModalStack,
  FilagoProvider,
  PanelLayout,
  ResourceIndexPage,
  SchemaRenderer,
  applyInputMask,
  createFilagoReactApp,
  matchesKeyBinding,
  renderSafeMarkdown,
  sanitizeHtml,
  useLocale,
} = await import('../src/index.js');
const { highlightCode } = await import('../src/utils/highlight.js');
const { ActionButton } = await import('../src/components/ActionButton.js');
const { axisTicks } = await import('../src/widget/charts.js');
const { ordersTable, schemaNode, sharedProps } = await import('./fixtures.js');

type Config = Parameters<typeof createFilagoReactApp>[0];

function withApp(ui: React.ReactElement, config: Config = {}) {
  const { router, calls } = recordingRouter();
  const registry = createFilagoReactApp({ router, ...config });
  const view = render(<FilagoProvider registry={registry}>{ui}</FilagoProvider>);
  return { ...view, calls };
}

afterEach(() => cleanup());

const options = [
  { value: 'a', label: 'Alpha' },
  { value: 'b', label: 'Beta' },
];

describe('read-only fields', () => {
  it('locks the controls that have no read-only state of their own', () => {
    const kinds = ['select', 'checkbox', 'toggle', 'radio', 'checkbox_list', 'toggle_buttons', 'slider'];
    for (const kind of kinds) {
      const { container } = withApp(
        <SchemaRenderer
          nodes={[schemaNode({ id: 'f', kind, path: 'f', props: { read_only: true, options } })]}
          state={{ f: 'a' }}
        />,
      );
      const controls = [...container.querySelectorAll('input,select,button')] as HTMLInputElement[];
      assert.ok(controls.length > 0, kind);
      assert.ok(controls.every((control) => control.disabled), kind);
      cleanup();
    }
  });

  it('does not add or remove the items of a read-only repeater', () => {
    withApp(
      <SchemaRenderer
        nodes={[
          schemaNode({ id: 'r', kind: 'repeater', path: 'r', props: { read_only: true, template: [] } }),
        ]}
        state={{ r: { a: {} } }}
      />,
    );
    assert.equal((screen.getByLabelText('Remove') as HTMLButtonElement).disabled, true);
    assert.equal((screen.getByText('Add item').closest('button') as HTMLButtonElement).disabled, true);
  });
});

describe('schemas', () => {
  it('gives the component of a custom entry the value from the server', () => {
    withApp(
      <SchemaRenderer
        nodes={[
          schemaNode({
            id: 'map',
            kind: 'custom_entry',
            path: 'map',
            props: { component: 'MapEntry', value: { lat: 51 } },
          }),
        ]}
        state={{}}
      />,
      { entries: { MapEntry: ({ value }) => <span>lat {(value as { lat: number }).lat}</span> } },
    );
    assert.ok(screen.getByText('lat 51'));
  });

  it('shows field actions only when the page can run them', () => {
    const nodes = [
      schemaNode({
        id: 'c',
        kind: 'text_input',
        path: 'c',
        props: { suffix_actions: [{ name: 'create', label: 'New customer' }] },
      }),
    ];
    const { rerender } = render(<SchemaRenderer nodes={nodes} state={{}} />);
    assert.ok(!screen.queryByText('New customer'));
    rerender(<SchemaRenderer nodes={nodes} state={{}} onTriggerAction={() => {}} />);
    assert.ok(screen.getByText('New customer'));
  });

  it('searches the options of a long checkbox list on the server', async () => {
    const searches: string[] = [];
    withApp(
      <SchemaRenderer
        nodes={[
          schemaNode({
            id: 'tags',
            kind: 'checkbox_list',
            path: 'tags',
            props: { options, searchable: true, async_options: true },
          }),
        ]}
        state={{}}
        onSearchOptions={async (_path, search) => {
          searches.push(search);
          return [{ value: 'z', label: 'Zulu' }];
        }}
      />,
    );
    assert.ok(screen.getByText('Alpha'));
    fireEvent.change(screen.getByLabelText('Search options'), { target: { value: 'zu' } });
    await waitFor(() => assert.ok(screen.getByText('Zulu')));
    assert.deepEqual(searches, ['zu']);
    fireEvent.change(screen.getByLabelText('Search options'), { target: { value: '' } });
    assert.ok(screen.getByText('Alpha'));
  });
});

describe('panel layout', () => {
  it('gives the language of the panel to the components', () => {
    const Locale = () => <span>locale {useLocale()}</span>;
    const filago = sharedProps();
    filago.panel.locale = 'fr_CA';
    withApp(
      <PanelLayout filago={filago}>
        <Locale />
      </PanelLayout>,
    );
    assert.ok(screen.getByText('locale fr-CA'));
  });

  it('shows the progress and the files of an import or export', () => {
    const listeners: Record<string, (payload: unknown) => void> = {};
    const channel = {
      listen(event: string, callback: (payload: unknown) => void) {
        listeners[event] = callback;
        return channel;
      },
      stopListening: () => channel,
    };
    const g = globalThis as { Echo?: unknown };
    g.Echo = { private: () => channel };
    try {
      const filago = sharedProps();
      filago.panel.reverb = { user_channel: 'user.7', panel_channel: 'panel' };
      const { calls } = withApp(<PanelLayout filago={filago}>page</PanelLayout>);
      const send = (update: Record<string, unknown>) =>
        act(() =>
          listeners['.filago.job.progress']({
            job_id: 'j1',
            kind: 'export',
            label: 'Orders',
            status: 'running',
            processed_rows: 10,
            total_rows: 40,
            failed_rows: 0,
            download_url: null,
            ...update,
          }),
        );
      send({});
      assert.ok(screen.getByText('Orders is in progress'));
      assert.ok(screen.getByText('Rows: 10 of 40'));
      send({ status: 'completed', processed_rows: 40, download_url: '/admin/_exports/download?id=j1' });
      assert.ok(!screen.queryByText('Orders is in progress'));
      assert.ok(screen.getByText('Orders is complete'));
      const link = screen.getByText('Download');
      link.addEventListener('click', (event) => {
        assert.equal(event.defaultPrevented, false);
        event.preventDefault();
      });
      fireEvent.click(link);
      assert.deepEqual(calls, []);
    } finally {
      delete g.Echo;
    }
  });
});

describe('table query', () => {
  it('sends changes that follow each other together, from the first page', async () => {
    window.history.replaceState({}, '', '/admin/orders?page=3');
    const { calls } = withApp(
      <ResourceIndexPage
        filago={sharedProps()}
        title="Orders"
        table={ordersTable({ tabs: [{ key: 'open', label: 'Open', active: false }] as never })}
      />,
    );
    fireEvent.change(screen.getByLabelText('Search'), { target: { value: 'pen' } });
    assert.equal(calls.length, 0);
    fireEvent.click(screen.getByText('Open'));
    assert.deepEqual(calls.map((call) => call.url), ['/admin/orders?search=pen&tab=open']);
  });
});

describe('action modals', () => {
  const layer = {
    frame: { action: 'import' },
    operation: 'import',
    actionToken: 'tok',
    opensModal: true,
    modal: { heading: 'Import', width: 'md', slide_over: false, submit_label: 'Start', a11y_role: 'dialog' },
    errors: {},
  } as never;
  const props = { layers: [layer], onCloseTop: () => {}, onLayerPatch: () => {} };

  it('cannot submit while a file uploads', () => {
    let submits = 0;
    const onSubmitTop = () => void submits++;
    const { container, rerender } = render(
      <ActionModalStack {...props} onSubmitTop={onSubmitTop} uploading />,
    );
    assert.equal((screen.getByText('Start') as HTMLButtonElement).disabled, true);
    fireEvent.submit(container.querySelector('form') as HTMLFormElement);
    assert.equal(submits, 0);
    rerender(<ActionModalStack {...props} onSubmitTop={onSubmitTop} />);
    fireEvent.submit(container.querySelector('form') as HTMLFormElement);
    assert.equal(submits, 1);
  });
});

describe('charts', () => {
  it('uses round numbers on the axis', () => {
    assert.deepEqual(axisTicks([3, 7, 5]), [0, 2, 4, 6, 8]);
    assert.deepEqual(axisTicks([0.1, 0.35]), [0, 0.1, 0.2, 0.3, 0.4]);
    assert.deepEqual(axisTicks([-5, 12]), [-5, 0, 5, 10, 15]);
    assert.deepEqual(axisTicks([]), [0, 0.5, 1]);
  });
});

describe('text functions', () => {
  it('applies a mask again to text that has its fixed digits', () => {
    let text = '';
    for (const digit of '123') text = applyInputMask(text + digit, '+44 999');
    assert.equal(text, '+44 123');
    assert.equal(applyInputMask('+44 12', '+44 999'), '+44 12');
  });

  it('matches a symbol that needs the Shift key', () => {
    const press = (key: string, init: KeyboardEventInit = {}) =>
      new KeyboardEvent('keydown', { key, ...init });
    assert.ok(matchesKeyBinding(press('?', { shiftKey: true }), '?'));
    assert.ok(!matchesKeyBinding(press('n', { shiftKey: true }), 'n'));
  });

  it('keeps an apostrophe in highlighted code', () => {
    assert.match(highlightCode("# don't", 'python'), /don&#39;t/);
    assert.match(highlightCode('SELECT 1 -- one', 'sql'), /fg-tok-comment">-- one/);
    assert.doesNotMatch(highlightCode('i--', 'js'), /comment/);
  });

  it('puts the lines of a paragraph or quote together', () => {
    assert.equal(renderSafeMarkdown('one\ntwo\n\nthree'), '<p>one\ntwo</p><p>three</p>');
    assert.equal(renderSafeMarkdown('> a\n> b\n- c'), '<blockquote>a\nb</blockquote><ul><li>c</li></ul>');
  });

  it('keeps telephone links and removes hidden script links', () => {
    assert.equal(sanitizeHtml('<a href="tel:+441">x</a>'), '<a href="tel:+441">x</a>');
    assert.equal(sanitizeHtml('<a href="java&#115;cript:alert(1)">x</a>'), '<a>x</a>');
  });
});

describe('action groups', () => {
  it('shows the menu outside of a table that scrolls, and closes it when the page scrolls', () => {
    const { container } = render(
      <ActionButton
        action={{ name: 'more', label: 'More', group: [{ name: 'copy', label: 'Copy' }] } as never}
        onTrigger={() => {}}
        onNavigate={() => {}}
      />,
    );
    const menu = container.querySelector('details') as HTMLDetailsElement;
    menu.open = true;
    fireEvent(menu, new Event('toggle'));
    assert.equal((container.querySelector('.fg-dropdown-panel') as HTMLElement).style.position, 'fixed');
    fireEvent.scroll(window);
    assert.equal(menu.open, false);
  });
});
