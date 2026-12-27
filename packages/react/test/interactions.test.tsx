import { installDom, mockFetch, recordingRouter } from './dom-setup.js';
installDom();

import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import React, { useState } from 'react';
const { act, render, screen, cleanup, fireEvent, waitFor } = await import('@testing-library/react');
const {
  ActionModalStack,
  FilagoProvider,
  ProfilePage,
  QueryBuilderInput,
  ResourceFormPage,
  ResourceIndexPage,
  ResourceViewPage,
  SchemaRenderer,
  TableRenderer,
  createFilagoReactApp,
  formatDateDisplay,
  matchesKeyBinding,
  renderSafeMarkdown,
  sanitizeHtml,
} = await import('../src/index.js');
const { removeFilter } = await import('../src/pages/tableState.js');
const { makeItemKey } = await import('../src/schema/collections.js');
const { ordersTable, schemaNode, sharedProps } = await import('./fixtures.js');

type SchemaNode = import('@filago/core').SchemaNode;
type State = Record<string, unknown>;

function withApp(ui: React.ReactElement) {
  const { router, calls } = recordingRouter();
  const registry = createFilagoReactApp({ router });
  const view = render(<FilagoProvider registry={registry}>{ui}</FilagoProvider>);
  return { ...view, calls };
}

/** Renders a schema with state that follows its changes. */
function StatefulSchema({
  nodes,
  initial,
  onState,
  ...props
}: {
  nodes: SchemaNode[];
  initial: State;
  onState?: (state: State) => void;
} & Partial<React.ComponentProps<typeof SchemaRenderer>>) {
  const [state, setState] = useState(initial);
  return (
    <SchemaRenderer
      {...props}
      nodes={nodes}
      state={state}
      onChange={(_path, _value, next) => {
        setState(next);
        onState?.(next);
      }}
    />
  );
}

afterEach(() => cleanup());

describe('repeater and builder fields', () => {
  const repeater = schemaNode({
    id: 'items',
    kind: 'repeater',
    path: 'items',
    props: {
      cloneable: true,
      template: [schemaNode({ id: 'name', kind: 'text_input', path: 'name', label: 'Name' })],
    },
  });
  const inputValues = () =>
    screen.getAllByRole('textbox').map((input) => (input as HTMLInputElement).value);

  it('shows items in key order and swaps the values when an item moves', () => {
    let state: State = {};
    withApp(
      <StatefulSchema
        nodes={[repeater]}
        initial={{ items: { b: { name: 'second' }, a: { name: 'first' } } }}
        onState={(next) => (state = next)}
      />,
    );
    assert.deepEqual(inputValues(), ['first', 'second']);
    fireEvent.click(screen.getAllByLabelText('Move down')[0]);
    assert.deepEqual(inputValues(), ['second', 'first']);
    assert.deepEqual(state, { items: { a: { name: 'second' }, b: { name: 'first' } } });
  });

  it('adds and clones items after the last item, whatever its key format', () => {
    withApp(
      <StatefulSchema nodes={[repeater]} initial={{ items: { zz: { name: 'only' } } }} />,
    );
    fireEvent.click(screen.getByLabelText('Clone'));
    fireEvent.click(screen.getByText('Add item'));
    assert.deepEqual(inputValues(), ['only', 'only', '']);

    let key = '';
    for (let i = 0; i < 50; i++) {
      const next = makeItemKey(key);
      assert.ok(next > key);
      key = next;
    }
  });

  it('shows the fields of the right block type after blocks swap places', () => {
    const builder = schemaNode({
      id: 'content',
      kind: 'builder',
      path: 'content',
      props: {
        blocks: [
          { type: 'heading', label: 'Heading' },
          { type: 'quote', label: 'Quote' },
        ],
        block_templates: {
          heading: [schemaNode({ id: 'text', kind: 'text_input', path: 'text', label: 'Text' })],
          quote: [schemaNode({ id: 'by', kind: 'text_input', path: 'by', label: 'Author' })],
        },
      },
      children: [
        schemaNode({
          id: 'w1',
          kind: 'builder_item',
          props: { item_key: 'a', block_type: 'heading' },
          children: [
            schemaNode({ id: 'w1t', kind: 'text_input', path: 'content.a.data.text', label: 'Text' }),
          ],
        }),
      ],
    });
    withApp(
      <StatefulSchema
        nodes={[builder]}
        initial={{
          content: {
            a: { type: 'heading', data: { text: 'Hello' } },
            b: { type: 'quote', data: { by: 'Ada' } },
          },
        }}
      />,
    );
    fireEvent.click(screen.getAllByLabelText('Move down')[0]);
    assert.deepEqual(inputValues(), ['Ada', 'Hello']);
    assert.ok(screen.getByLabelText('Author'));
  });
});

describe('form schema', () => {
  it('sends the server index of a wizard step when an earlier step is hidden', async () => {
    const steps: number[] = [];
    const step = (id: string, visible = true) =>
      schemaNode({ id, kind: 'wizard_step', label: id, visible, children: [] });
    withApp(
      <SchemaRenderer
        nodes={[
          schemaNode({
            id: 'wizard',
            kind: 'wizard',
            children: [step('One', false), step('Two'), step('Three')],
          }),
        ]}
        state={{}}
        onValidateWizardStep={async (_id, index) => {
          steps.push(index);
          return { valid: true };
        }}
      />,
    );
    fireEvent.click(screen.getByText('Next'));
    await waitFor(() => assert.deepEqual(steps, [1]));
  });

  it('formats dates in one pass, so that values are never read as tokens', () => {
    assert.equal(formatDateDisplay('2026-03-05', 'D MMMM YYYY'), '5 March 2026');
    assert.equal(formatDateDisplay('2026-12-25', 'DD/MM/YYYY'), '25/12/2026');
  });

  it('keeps the uploads that succeeded when a later file fails', async () => {
    let state: State = {};
    withApp(
      <StatefulSchema
        nodes={[
          schemaNode({ id: 'files', kind: 'file_upload', path: 'files', props: { multiple: true } }),
        ]}
        initial={{ files: ['old.txt'] }}
        onState={(next) => (state = next)}
        onUpload={async (file: File) => {
          if (file.name === 'bad.txt') throw new Error('The file is too large.');
          return { token: `up_${file.name}`, meta: { name: file.name, size_bytes: 1, mime: 'text/plain' } };
        }}
      />,
    );
    const input = document.querySelector<HTMLInputElement>('input[type="file"]');
    assert.ok(input);
    fireEvent.change(input, {
      target: { files: [new File(['a'], 'ok.txt'), new File(['b'], 'bad.txt')] },
    });
    await waitFor(() => assert.ok(screen.getByText(/too large/)));
    assert.deepEqual(state, { files: ['old.txt', 'up_ok.txt'] });
  });

  it('keeps a comma while the user types a list in the query builder', () => {
    function Harness() {
      const [value, setValue] = useState<unknown>({
        combiner: 'and',
        children: [{ key: 'sku', operator: 'in', value: [] }],
      });
      return (
        <QueryBuilderInput
          rules={[{ column: 'sku', label: 'SKU', kind: 'text', operators: ['in'] }]}
          value={value}
          onChange={setValue}
        />
      );
    }
    withApp(<Harness />);
    const input = screen.getByLabelText('Values, with a comma between them') as HTMLInputElement;
    fireEvent.change(input, { target: { value: 'a,' } });
    assert.equal(input.value, 'a,');
    fireEvent.change(input, { target: { value: 'a, b' } });
    assert.equal(input.value, 'a, b');
  });
});

describe('tables', () => {
  function renderInlineCell() {
    const commits: unknown[] = [];
    withApp(
      <TableRenderer
        table={ordersTable({
          columns: [
            { key: 'number', kind: 'text_input_inline', label: 'Order', sortable: false, toggleable: false, visible: true },
          ],
        })}
        onInlineCellChange={(_key, _column, value) => {
          commits.push(value);
        }}
      />,
    );
    const input = screen.getByLabelText('Order of ord_1') as HTMLInputElement;
    input.focus();
    fireEvent.change(input, { target: { value: 'INV-2' } });
    return { commits, input };
  }

  it('commits an inline cell once on Enter and never on Escape', () => {
    const entered = renderInlineCell();
    fireEvent.keyDown(entered.input, { key: 'Enter' });
    assert.deepEqual(entered.commits, ['INV-2']);
    cleanup();

    const escaped = renderInlineCell();
    fireEvent.keyDown(escaped.input, { key: 'Escape' });
    assert.deepEqual(escaped.commits, []);
    assert.equal(escaped.input.value, 'INV-1');
  });

  it('removes one part of a filter and keeps the rest', () => {
    const filters = { created: { from: 'x', until: 'y' }, 'a.b': 1, status: 'open' };
    assert.deepEqual(removeFilter(filters, 'created.from'), {
      created: { until: 'y' },
      'a.b': 1,
      status: 'open',
    });
    assert.deepEqual(removeFilter({ created: { from: 'x' } }, 'created.from'), {});
    assert.deepEqual(removeFilter(filters, 'a.b'), {
      created: { from: 'x', until: 'y' },
      status: 'open',
    });
    assert.deepEqual(removeFilter({ status: 'open' }, 'status'), {});
  });

  it('sends an empty sort when sorting is cleared, so that a saved sort does not return', () => {
    const { calls } = withApp(
      <ResourceIndexPage
        filago={sharedProps()}
        title="Orders"
        table={ordersTable({ query: { sort: { column: 'number', direction: 'desc' } } })}
      />,
    );
    fireEvent.click(screen.getByRole('button', { name: /order #/i }));
    assert.equal(new URL(calls[0].url, 'http://x').searchParams.get('sort'), '');
  });

  it('sends the hidden columns with a relation table request and reports a failure', async () => {
    const fetchMock = mockFetch(() => ({
      status: 500,
      body: { error: 'The relation is not available.' },
    }));
    try {
      withApp(
        <ResourceViewPage
          filago={sharedProps()}
          title="Customer"
          infolist={{ context_token: 'tok', revision: 1, state: {}, nodes: [] }}
          relation_managers={[
            {
              key: 'orders',
              title: 'Orders',
              relationship_type: 'has_many',
              table: ordersTable({ hidden_columns: ['notes'] }),
            },
          ]}
        />,
      );
      fireEvent.click(screen.getByRole('button', { name: /order #/i }));
      await waitFor(() => assert.ok(screen.getByText(/The relation is not available/)));
      assert.match(fetchMock.calls[0].url, /hidden_columns=notes/);
    } finally {
      fetchMock.restore();
    }
  });
});

describe('actions', () => {
  const modal = {
    heading: 'Export orders',
    width: 'md',
    slide_over: false,
    submit_label: 'Submit',
    a11y_role: 'dialog',
  };

  function indexWithAction(opensModal: boolean) {
    return (
      <ResourceIndexPage
        filago={sharedProps()}
        title="Orders"
        table={ordersTable({
          header_actions: [{ name: 'export', label: 'Export', opens_modal: opensModal }],
        })}
      />
    );
  }

  /** Answers a mount and a submit, and records the requests. */
  function mockActionServer(outcome: Record<string, unknown>, opensModal = true) {
    return mockFetch(({ url }) => ({
      body: url.includes('/_action/mount')
        ? { operation: 'export', action_token: 'tok_1', modal, opens_modal: opensModal }
        : { outcome },
    }));
  }

  it('closes the modal when the action starts a download', async () => {
    const { restore } = mockActionServer({ type: 'download', download_url: '#export.csv' });
    try {
      withApp(indexWithAction(true));
      fireEvent.click(screen.getByText('Export'));
      await waitFor(() => assert.ok(screen.getByText('Export orders')));
      fireEvent.click(screen.getByText('Submit'));
      await waitFor(() => assert.ok(!screen.queryByText('Export orders')));
    } finally {
      restore();
    }
  });

  it('runs an action that has no modal with one click', async () => {
    const { calls: requests, restore } = mockActionServer({ type: 'reload' }, false);
    try {
      const { calls } = withApp(indexWithAction(false));
      fireEvent.click(screen.getByText('Export'));
      await waitFor(() => assert.deepEqual(calls.map((call) => call.method), ['reload']));
      assert.equal(requests.length, 2);
      assert.ok(!screen.queryByText('Export orders'));
    } finally {
      restore();
    }
  });

  it('ignores the evaluation of a modal that another modal replaced', async () => {
    let answer: (res: Response) => void = () => {};
    const originalFetch = globalThis.fetch;
    globalThis.fetch = () => new Promise<Response>((resolve) => (answer = resolve));
    const layer = (token: string, name: string) => ({
      frame: { action: token },
      operation: token,
      actionToken: token,
      modal,
      errors: {},
      schema: {
        context_token: `ctx_${token}`,
        revision: 1,
        state: { name },
        nodes: [
          schemaNode({
            id: 'name',
            kind: 'text_input',
            path: 'name',
            label: 'Name',
            live: { mode: 'change', debounce_ms: 0 },
          }),
        ],
      },
    });
    const patches: { state_patch?: unknown }[] = [];
    const stack = (item: ReturnType<typeof layer>) => (
      <ActionModalStack
        layers={[item] as never}
        onCloseTop={() => {}}
        onSubmitTop={() => {}}
        onLayerPatch={(_index, patch) => patches.push(patch)}
        evaluateUrl="/admin/_schema/evaluate"
      />
    );
    try {
      const { rerender } = render(stack(layer('first', 'A')));
      fireEvent.change(screen.getByLabelText('Name'), { target: { value: 'AB' } });
      rerender(stack(layer('second', 'B')));
      await act(async () => {
        answer(new Response(JSON.stringify({ revision: 2, state_patch: { name: 'WRONG' } })));
        await new Promise((resolve) => setTimeout(resolve, 10));
      });
      assert.ok(!patches.some((patch) => patch.state_patch));
      assert.equal((screen.getByLabelText('Name') as HTMLInputElement).value, 'B');
    } finally {
      globalThis.fetch = originalFetch;
    }
  });
});

describe('pages', () => {
  it('starts again from the server schema after "create another"', async () => {
    const { restore } = mockFetch(() => ({ body: { key: '1' } }));
    try {
      withApp(
        <ResourceFormPage
          filago={sharedProps()}
          title="New order"
          operation="create"
          submit_url="/admin/orders"
          schema={{
            context_token: 'tok',
            revision: 1,
            state: { name: 'default' },
            nodes: [schemaNode({ id: 'name', kind: 'text_input', path: 'name', label: 'Name' })],
          }}
        />,
      );
      const input = screen.getByLabelText('Name') as HTMLInputElement;
      fireEvent.change(input, { target: { value: 'changed' } });
      fireEvent.click(screen.getByText(/create another/i));
      await waitFor(() => assert.equal(input.value, 'default'));
    } finally {
      restore();
    }
  });

  it('shows password errors next to the password fields', async () => {
    const { restore } = mockFetch(() => ({
      status: 422,
      body: { errors: { current_password: ['The password is incorrect.'] } },
    }));
    try {
      withApp(<ProfilePage filago={sharedProps()} />);
      fireEvent.submit(screen.getByRole('button', { name: 'Update password' }).closest('form')!);
      await waitFor(() => assert.ok(screen.getByText('The password is incorrect.')));
    } finally {
      restore();
    }
  });

});

describe('text helpers', () => {
  it('sanitizes HTML that hides unsafe content from simple patterns', () => {
    for (const html of [
      '<img src=x onerror=alert(1)>',
      '<img/onerror=alert(1) src=x>',
      '<svg><script>alert(1)</script></svg>',
      '<scr<script>x</script>ipt>alert(1)</script>',
      '<a href="java&#115;cript:alert(1)">x</a>',
      '<a href=" javascript:alert(1)">x</a>',
      '<a href="data:text/html,x">x</a>',
      '<iframe srcdoc="<script>alert(1)</script>">',
      '<p style="background:url(javascript:alert(1))">x</p>',
    ]) {
      const container = document.createElement('div');
      container.innerHTML = sanitizeHtml(html);
      assert.ok(!container.querySelector('script,iframe,svg'), html);
      for (const el of container.querySelectorAll('*')) {
        for (const attr of el.attributes) {
          assert.doesNotMatch(attr.name, /^(on|style|srcdoc)/, html);
          assert.doesNotMatch(attr.value, /^\s*(javascript|data):/i, html);
        }
      }
    }
  });

  it('keeps allowed HTML, closes open tags, and escapes stray characters', () => {
    assert.equal(
      sanitizeHtml('<p>1 < 2 &amp; <strike>old</strike><img src="/a.png" alt="A">'),
      '<p>1 &lt; 2 &amp; <s>old</s><img src="/a.png" alt="A"></p>',
    );
    assert.equal(sanitizeHtml('</div><b>x</b>'), '<b>x</b>');
    assert.equal(
      sanitizeHtml('<a href="https://x.test/?a=1&amp;b=2" target="_blank">x</a>'),
      '<a href="https://x.test/?a=1&amp;b=2" target="_blank" rel="noopener noreferrer">x</a>',
    );
  });

  it('does not change emphasis characters inside Markdown links and code', () => {
    const html = renderSafeMarkdown('[a_b](https://x.test/a_b_c) `x_y_z` snake_case_name _yes_');
    assert.match(html, /href="https:\/\/x\.test\/a_b_c"/);
    assert.match(html, /<code>x_y_z<\/code>/);
    assert.match(html, /snake_case_name <em>yes<\/em>/);
  });

  it('does not treat typing as a key binding', () => {
    const event = (target: HTMLElement, init: KeyboardEventInit) => {
      const e = new window.KeyboardEvent('keydown', { ...init, bubbles: true });
      Object.defineProperty(e, 'target', { value: target });
      return e;
    };
    const input = document.createElement('input');
    assert.equal(matchesKeyBinding(event(input, { key: 'n' }), 'n'), false);
    assert.equal(matchesKeyBinding(event(document.body, { key: 'n' }), 'n'), true);
    assert.equal(matchesKeyBinding(event(input, { key: 's', ctrlKey: true }), 'mod+s'), true);
    assert.equal(matchesKeyBinding(event(document.body, { key: 'k', ctrlKey: true }), 'k'), false);
  });
});

describe('links and cell values from record data', () => {
  it('shows a script URL as text in a cell and in an entry', () => {
    const table = ordersTable({
      rows: [
        {
          key: 'ord_1',
          cells: { number: { value: 'INV-1', formatted: 'INV-1', url: 'javascript:alert(1)' } },
          actions: [{ name: 'go', label: 'Go', url: 'java\nscript:alert(1)', opens_modal: false }],
        },
      ],
    } as Partial<import('@filago/core').TablePayload>);
    const { container } = withApp(
      <>
        <TableRenderer table={table} />
        <SchemaRenderer
          nodes={[
            schemaNode({
              id: 'site',
              kind: 'text_entry',
              path: 'site',
              props: { formatted: 'Site', url: 'JavaScript:alert(1)' },
            }),
          ]}
          state={{}}
        />
      </>,
    );
    assert.ok(screen.getByText('INV-1'));
    assert.ok(screen.getByText('Site'));
    assert.equal(container.querySelectorAll('a').length, 0);
  });

  it('does not show the raw value when the formatted value is empty', () => {
    const table = ordersTable({
      rows: [{ key: 'ord_1', cells: { number: { value: 'secret', formatted: '' } }, actions: [] }],
    });
    withApp(<TableRenderer table={table} />);
    assert.ok(!screen.queryByText('secret'));
  });
});
