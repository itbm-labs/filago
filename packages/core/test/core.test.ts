import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  ActionStackClient,
  SchemaEvaluatorClient,
  WIRE_VERSION,
  applyNodePatches,
  applyStatePatch,
  mutateTableCell,
  type SchemaNode,
} from '../src/index.js';

describe('@filago/core protocol clients', () => {
  it('applies dot-notation state_patch and recursive node_patches immutably', () => {
    const initialState = {
      is_tax_exempt: false,
      shipping: { city: 'London', country: 'GB' },
    };
    const nextState = applyStatePatch(initialState, {
      'shipping.city': 'Manchester',
      vat_number: 'GB999999973',
    });

    assert.equal((initialState.shipping as Record<string, unknown>).city, 'London');
    assert.equal((nextState.shipping as Record<string, unknown>).city, 'Manchester');
    assert.equal(nextState.vat_number, 'GB999999973');

    const nodes: SchemaNode[] = [
      {
        id: 'section_billing',
        kind: 'section',
        visible: true,
        children: [
          {
            id: 'field_customer_id',
            kind: 'select',
            path: 'customer_id',
            visible: true,
            props: { options: [{ value: 'c1', label: 'Northwind' }] },
          },
          {
            id: 'field_vat_number',
            kind: 'text_input',
            path: 'vat_number',
            visible: false,
          },
        ],
      },
    ];

    const patched = applyNodePatches(nodes, {
      field_vat_number: { visible: true, required: true },
      field_customer_id: { options_append: [{ value: 'c2', label: 'Globex UK' }] },
    });

    assert.equal(patched[0].children?.[1].visible, true);
    assert.equal(patched[0].children?.[1].required, true);
    const opts = patched[0].children?.[0].props?.options as Array<{ value: string }>;
    assert.equal(opts.length, 2);
    assert.equal(opts[1].value, 'c2');
  });

  it('discards out-of-order reactive revisions to prevent stale responses clobbering input', async () => {
    let callCount = 0;
    const client = new SchemaEvaluatorClient({
      evaluateUrl: '/admin/_schema/evaluate',
      fetchImpl: async (_url, init) => {
        callCount++;
        const body = JSON.parse(String(init?.body)) as { revision: number };
        // Simulate server returning an outdated revision on the first call.
        const returnedRev = callCount === 1 ? 0 : body.revision;
        return new Response(
          JSON.stringify({
            wire_version: WIRE_VERSION,
            revision: returnedRev,
            state_patch: { vat_number: `REV_${returnedRev}` },
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        );
      },
    });

    const stale = await client.evaluate({
      contextToken: 'tok',
      triggerPath: 'a',
      triggerEvent: 'change',
      state: { a: 1 },
    });
    assert.equal(stale, null, 'stale revision response must be discarded');

    const fresh = await client.evaluate({
      contextToken: 'tok',
      triggerPath: 'a',
      triggerEvent: 'change',
      state: { a: 2 },
    });
    assert.ok(fresh);
    assert.equal(fresh.state_patch?.vat_number, 'REV_3');
  });

  it('patches parent modal state and options when nested Action modal closes', async () => {
    const stack = new ActionStackClient({
      mountUrl: '/admin/_action/mount',
      submitUrl: '/admin/_action/submit',
      fetchImpl: async (url, init) => {
        const req = JSON.parse(String(init?.body));
        if (String(url).endsWith('/mount')) {
          const isChild = req.mount_stack.length === 2;
          return new Response(
            JSON.stringify({
              wire_version: WIRE_VERSION,
              operation: isChild ? 'edit.createOption' : 'edit',
              action_token: isChild ? 'tok_child' : 'tok_parent',
              modal: {
                heading: isChild ? 'Create Customer' : 'Edit Order',
                width: 'lg',
                slide_over: false,
                submit_label: 'Save',
                cancel_label: 'Cancel',
                close_by_click: false,
                a11y_role: 'dialog',
              },
              schema: {
                context_token: 'tok',
                revision: 1,
                state: isChild ? { name: '' } : { customer_id: 'cust_9' },
                nodes: isChild
                  ? [{ id: 'field_name', kind: 'text_input', path: 'name', visible: true }]
                  : [
                      {
                        id: 'field_customer_id',
                        kind: 'select',
                        path: 'customer_id',
                        visible: true,
                        props: { options: [{ value: 'cust_9', label: 'Northwind' }] },
                      },
                    ],
              },
            }),
            { status: 200 },
          );
        }

        return new Response(
          JSON.stringify({
            wire_version: WIRE_VERSION,
            outcome: {
              type: 'close',
              parent_state_patch: { customer_id: 'cust_88' },
              parent_node_patches: {
                field_customer_id: {
                  options_append: [{ value: 'cust_88', label: 'Globex UK' }],
                },
              },
            },
          }),
          { status: 200 },
        );
      },
    });

    await stack.mount({ contextToken: 'ctx', frame: { action: 'edit', record_key: 'ord_104' } });
    await stack.mount({
      contextToken: 'ctx',
      frame: { action: 'createOption', component_path: 'customer_id' },
    });
    assert.equal(stack.stack.length, 2);

    await stack.submit({ name: 'Globex UK' });
    assert.equal(stack.stack.length, 1);
    assert.equal(stack.current?.schema?.state.customer_id, 'cust_88');
    const opts = stack.current?.schema?.nodes[0].props?.options as Array<{ value: string }>;
    assert.equal(opts.length, 2);
    assert.equal(opts[1].value, 'cust_88');
  });

  it('returns authoritative previous_cell rollback metadata when inline cell mutation fails', async () => {
    const res = await mutateTableCell({
      url: '/admin/_table/cell',
      contextToken: 'tok',
      recordKey: 'ord_101',
      column: 'status',
      value: 'paid',
      fetchImpl: async () =>
        new Response(
          JSON.stringify({
            wire_version: WIRE_VERSION,
            error: 'Cannot mark an order with zero line items as paid.',
            previous_cell: { value: 'pending', badge_color: 'warning' },
          }),
          { status: 422 },
        ),
    });

    assert.equal(res.ok, false);
    if (!res.ok) {
      assert.equal(res.status, 422);
      assert.ok(res.previousCell, 'previous_cell must be present on 422');
      assert.equal(res.previousCell?.value, 'pending');
      assert.equal(res.previousCell?.badge_color, 'warning');
    }
  });
});
