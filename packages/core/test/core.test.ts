import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import {
  ActionStackClient,
  SchemaEvaluatorClient,
  WIRE_VERSION,
  FilagoRequestError,
  applyNodePatches,
  applyStatePatch,
  createDefaultRouter,
  createFilagoEndpoints,
  deleteStagedUpload,
  isSafeLink,
  mutateTableCell,
  reorderTableRows,
  safeParseJson,
  stageUpload,
  subscribeChannelEvents,
  subscribeFilagoReverb,
  validateWizardStep,
  type EchoChannelLike,
  type EchoLike,
  type FilagoRouter,
  type PanelConfig,
  type SchemaNode,
  type TableQueryState,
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

  it('handles clear_options and children replacement in applyNodePatches', () => {
    const nodes: SchemaNode[] = [
      {
        id: 'section_dynamic',
        kind: 'section',
        visible: true,
        children: [
          {
            id: 'field_city',
            kind: 'select',
            path: 'city',
            visible: true,
            props: {
              options: [
                { value: 'lon', label: 'London' },
                { value: 'man', label: 'Manchester' },
              ],
            },
          },
        ],
      },
    ];

    const cleared = applyNodePatches(nodes, {
      field_city: { clear_options: true },
    });
    assert.deepEqual(cleared[0].children?.[0].props?.options, []);
    // Ensure immutability of original nodes.
    assert.equal((nodes[0].children?.[0].props?.options as unknown[]).length, 2);

    const clearedAndAppended = applyNodePatches(nodes, {
      field_city: {
        clear_options: true,
        options_append: [{ value: 'nyc', label: 'New York' }],
      },
    });
    assert.deepEqual(clearedAndAppended[0].children?.[0].props?.options, [
      { value: 'nyc', label: 'New York' },
    ]);

    const replacedChildren = applyNodePatches(nodes, {
      section_dynamic: {
        children: [
          {
            id: 'field_state',
            kind: 'text_input',
            path: 'state',
            visible: true,
          },
        ],
      },
    });
    assert.equal(replacedChildren[0].children?.length, 1);
    assert.equal(replacedChildren[0].children?.[0].id, 'field_state');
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

  it('forwards prevState as prev_state in SchemaEvaluatorClient.evaluate', async () => {
    let capturedBody: Record<string, unknown> | null = null;
    const client = new SchemaEvaluatorClient({
      evaluateUrl: '/admin/_schema/evaluate',
      fetchImpl: async (_url, init) => {
        capturedBody = JSON.parse(String(init?.body)) as Record<string, unknown>;
        return new Response(
          JSON.stringify({
            wire_version: WIRE_VERSION,
            revision: capturedBody.revision,
          }),
          { status: 200 },
        );
      },
    });

    await client.evaluate({
      contextToken: 'ctx_1',
      triggerPath: 'country',
      triggerEvent: 'change',
      prevState: { country: 'GB', city: 'London' },
      state: { country: 'US', city: 'London' },
    });

    assert.ok(capturedBody);
    assert.deepEqual((capturedBody as Record<string, unknown>).prev_state, {
      country: 'GB',
      city: 'London',
    });
  });

  it('validates wizard steps via POST /_schema/validate-step on client and standalone helper', async () => {
    const requests: Array<{ url: string; method?: string; body: Record<string, unknown> }> = [];
    const client = new SchemaEvaluatorClient({
      evaluateUrl: '/admin/acme/_schema/evaluate',
      headers: { 'X-XSRF-TOKEN': 'tok123' },
      fetchImpl: async (url, init) => {
        const body = JSON.parse(String(init?.body)) as Record<string, unknown>;
        requests.push({ url: String(url), method: init?.method, body });
        if (body.step_index === 0) {
          return new Response(
            JSON.stringify({
              wire_version: WIRE_VERSION,
              valid: false,
              errors: { email: ['The email field is required.'] },
            }),
            { status: 422 },
          );
        }
        return new Response(
          JSON.stringify({
            wire_version: WIRE_VERSION,
            valid: true,
          }),
          { status: 200 },
        );
      },
    });

    const invalid = await client.validateWizardStep({
      contextToken: 'ctx_wiz',
      wizardId: 'checkout_wizard',
      stepIndex: 0,
      state: { email: '' },
    });
    assert.equal(invalid.valid, false);
    assert.deepEqual(invalid.errors, { email: ['The email field is required.'] });
    assert.equal(requests[0].url, '/admin/acme/_schema/validate-step');
    assert.equal(requests[0].method, 'POST');
    assert.equal(requests[0].body.wizard_id, 'checkout_wizard');

    const valid = await client.validateWizardStep({
      contextToken: 'ctx_wiz',
      wizardId: 'checkout_wizard',
      stepIndex: 1,
      state: { email: 'ops@acme.test' },
      validateStepUrl: '/custom/_schema/validate-step',
    });
    assert.equal(valid.valid, true);
    assert.equal(requests[1].url, '/custom/_schema/validate-step');

    await assert.rejects(
      () =>
        validateWizardStep({
          contextToken: 'ctx_wiz',
          wizardId: 'checkout_wizard',
          stepIndex: 0,
          state: {},
          validateStepUrl: '/admin/_schema/validate-step',
          fetchImpl: async () => new Response('<html>500 Error</html>', { status: 500 }),
        }),
      /HTTP 500/,
    );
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
              operation: isChild ? 'edit/createOption@customer_id' : 'edit',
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

  it('forwards selectAll/tableQuery, supports patchLayer, and preserves parent patches when last modal pops', async () => {
    const received: Record<string, Record<string, unknown>> = {};
    const tableQuery: TableQueryState = {
      tab: 'active',
      search: 'northwind',
      sort: { column: 'created_at', direction: 'desc' },
      filters: { status: 'pending' },
    };

    const stack = new ActionStackClient({
      mountUrl: '/admin/_action/mount',
      submitUrl: '/admin/_action/submit',
      fetchImpl: async (url, init) => {
        const req = JSON.parse(String(init?.body)) as Record<string, unknown>;
        if (String(url).endsWith('/mount')) {
          received.mount = req;
          return new Response(
            JSON.stringify({
              wire_version: WIRE_VERSION,
              operation: 'bulk_approve',
              action_token: 'tok_bulk',
              modal: {
                heading: 'Approve All',
                width: 'md',
                slide_over: false,
                submit_label: 'Approve',
                cancel_label: 'Cancel',
                close_by_click: true,
                a11y_role: 'dialog',
              },
              schema: {
                context_token: 'ctx_modal',
                revision: 1,
                state: { reason: '', notify: false },
                nodes: [
                  { id: 'field_reason', kind: 'text_input', path: 'reason', visible: true },
                  { id: 'field_note', kind: 'text_input', path: 'note', visible: false },
                ],
              },
            }),
            { status: 200 },
          );
        }
        received.submit = req;
        return new Response(
          JSON.stringify({
            wire_version: WIRE_VERSION,
            outcome: {
              type: 'close',
              parent_state_patch: { customer_id: 'cust_new' },
              parent_node_patches: {
                field_customer_id: {
                  options_append: [{ value: 'cust_new', label: 'New Customer' }],
                },
              },
            },
          }),
          { status: 200 },
        );
      },
    });

    const mounted = await stack.mount({
      contextToken: 'ctx_table',
      frame: { action: 'bulk_approve' },
      selectAll: true,
      tableQuery,
    });
    assert.equal(mounted.selectAll, true);
    assert.deepEqual(mounted.tableQuery, tableQuery);
    assert.equal(received.mount.select_all, true);
    assert.deepEqual(received.mount.table_query, tableQuery);

    // Live reactivity inside mounted modal via patchLayer.
    const patched = stack.patchLayer(0, {
      revision: 2,
      state_patch: { notify: true },
      node_patches: { field_note: { visible: true, required: true } },
      errors: { reason: ['Required'] },
    });
    assert.ok(patched);
    assert.equal(stack.current?.schema?.revision, 2);
    assert.equal(stack.current?.schema?.state.notify, true);
    assert.equal(stack.current?.schema?.nodes[1].visible, true);
    assert.equal(stack.current?.schema?.nodes[1].required, true);
    assert.deepEqual(stack.current?.errors, { reason: ['Required'] });
    assert.equal(stack.patchLayer(99, { revision: 3 }), undefined);

    const submitResp = await stack.submit({ reason: 'Quarterly batch', notify: true });
    assert.equal(stack.current, undefined);
    assert.equal(received.submit.select_all, true);
    assert.deepEqual(received.submit.table_query, tableQuery);
    assert.deepEqual(submitResp.outcome.parent_state_patch, { customer_id: 'cust_new' });
    assert.deepEqual(submitResp.outcome.parent_node_patches, {
      field_customer_id: {
        options_append: [{ value: 'cust_new', label: 'New Customer' }],
      },
    });
  });

  it('handles non-JSON HTTP error responses cleanly without SyntaxError in actionStack and tableClient', async () => {
    const emptyParsed = await safeParseJson(new Response('', { status: 403 }));
    assert.deepEqual(emptyParsed, {});
    const htmlParsed = await safeParseJson(new Response('<html><body>Forbidden</body></html>', { status: 403 }));
    assert.deepEqual(htmlParsed, {});

    // tableClient: HTML 500 error falls back cleanly without throwing SyntaxError.
    const htmlCellErr = await mutateTableCell({
      url: '/admin/_table/cell',
      contextToken: 'tok',
      recordKey: 'ord_1',
      column: 'status',
      value: 'paid',
      fetchImpl: async () => new Response('<html>500 Internal Server Error</html>', { status: 500 }),
    });
    assert.equal(htmlCellErr.ok, false);
    if (!htmlCellErr.ok) {
      assert.equal(htmlCellErr.status, 500);
      assert.equal(htmlCellErr.error, '');
      assert.equal(htmlCellErr.status, 500);
      assert.equal(htmlCellErr.previousCell, undefined);
    }

    // tableClient: JSON error without previous_cell leaves the rollback value to the caller.
    const partialCellErr = await mutateTableCell({
      url: '/admin/_table/cell',
      contextToken: 'tok',
      recordKey: 'ord_1',
      column: 'status',
      value: 'paid',
      fetchImpl: async () =>
        new Response(JSON.stringify({ error: 'Permission denied' }), { status: 403 }),
    });
    assert.equal(partialCellErr.ok, false);
    if (!partialCellErr.ok) {
      assert.equal(partialCellErr.status, 403);
      assert.equal(partialCellErr.error, 'Permission denied');
      assert.deepEqual(partialCellErr.previousCell, undefined);
    }

    // reorderTableRows: non-JSON 403 error throws informative Error.
    await assert.rejects(
      () =>
        reorderTableRows({
          url: '/admin/_table/reorder',
          contextToken: 'tok',
          orderedKeys: ['1', '2'],
          fetchImpl: async () => new Response('', { status: 403 }),
        }),
      /HTTP 403/,
    );

    // actionStack: mount HTML 403 and submit HTML 500 / JSON 500 never throw SyntaxError.
    const stackMountFail = new ActionStackClient({
      mountUrl: '/admin/_action/mount',
      submitUrl: '/admin/_action/submit',
      fetchImpl: async () => new Response('<h1>403 Forbidden</h1>', { status: 403 }),
    });
    await assert.rejects(
      () => stackMountFail.mount({ contextToken: 'ctx', frame: { action: 'delete' } }),
      /HTTP 403/,
    );

    let submitResponse: Response = new Response('<html>500 Crash</html>', { status: 500 });
    const stackSubmitFail = new ActionStackClient({
      mountUrl: '/admin/_action/mount',
      submitUrl: '/admin/_action/submit',
      fetchImpl: async (url) => {
        if (String(url).endsWith('/mount')) {
          return new Response(
            JSON.stringify({
              wire_version: WIRE_VERSION,
              operation: 'delete',
              action_token: 'tok_del',
              modal: {
                heading: 'Delete',
                width: 'sm',
                slide_over: false,
                submit_label: 'Delete',
                cancel_label: 'Cancel',
                close_by_click: true,
                a11y_role: 'alertdialog',
              },
            }),
            { status: 200 },
          );
        }
        return submitResponse;
      },
    });

    await stackSubmitFail.mount({ contextToken: 'ctx', frame: { action: 'delete' } });
    await assert.rejects(() => stackSubmitFail.submit(), (err: unknown) => {
      assert.ok(err instanceof Error);
      assert.notEqual(err.name, 'SyntaxError');
      assert.match(err.message, /HTTP 500/);
      return true;
    });

    submitResponse = new Response(JSON.stringify({ error: 'Upstream timeout' }), { status: 502 });
    await assert.rejects(() => stackSubmitFail.submit(), (err: unknown) => {
      assert.ok(err instanceof FilagoRequestError);
      assert.equal(err.status, 502);
      assert.equal(err.message, 'Upstream timeout');
      return true;
    });

    // 422 validation failure without outcome field populates top.errors cleanly.
    submitResponse = new Response(
      JSON.stringify({
        wire_version: WIRE_VERSION,
        errors: { confirmation: ['Please type DELETE'] },
      }),
      { status: 422 },
    );
    const validationResp = await stackSubmitFail.submit();
    assert.equal(validationResp.outcome.type, 'halt');
    assert.deepEqual(stackSubmitFail.current?.errors, {
      confirmation: ['Please type DELETE'],
    });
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
      assert.equal(res.previousCell?.value, 'pending');
      assert.equal(res.previousCell?.badge_color, 'warning');
    }
  });

  it('derives all canonical sub-protocol and auth endpoints in createFilagoEndpoints', () => {
    const basePanel: PanelConfig = {
      id: 'admin',
      path: '/admin/',
      brand_name: 'Commerce',
      locale: 'en',
      dir: 'ltr',
      dark_mode: 'system',
      colors: {
        primary: 'amber',
        danger: 'rose',
        success: 'emerald',
        warning: 'amber',
        info: 'sky',
        gray: 'zinc',
      },
      layout: {
        top_navigation: false,
        sidebar_collapsible: true,
        spa_prefetch: true,
      },
      reverb: {},
    };

    const tenantEndpoints = createFilagoEndpoints(basePanel, {
      tenant: { id: 't1', slug: 'acme', name: 'Acme', url: '/admin/acme' },
    });
    assert.equal(tenantEndpoints.base, '/admin/acme');
    assert.equal(tenantEndpoints.schemaValidateStep, '/admin/acme/_schema/validate-step');
    assert.equal(tenantEndpoints.uploadsDelete, '/admin/acme/_uploads');
    assert.equal(tenantEndpoints.relationTable, '/admin/acme/_relation/table');
    assert.equal(tenantEndpoints.exportDownload, '/admin/acme/_exports/download');
    assert.equal(tenantEndpoints.importFailed, '/admin/acme/_imports/failed');
    assert.equal(tenantEndpoints.logout, '/admin/logout');
    assert.equal(tenantEndpoints.profile, '/admin/acme/profile');

    const overridden = createFilagoEndpoints(
      {
        ...basePanel,
        upload_stage_url: '/custom/stage',
        auth_urls: {
          logout: '/auth/sign-out',
          profile: '/auth/me',
          mfa: '/auth/2fa',
        },
      },
      {
        logout_url: '/explicit/logout',
      },
    );
    assert.equal(overridden.uploadsStage, '/custom/stage');
    assert.equal(overridden.logout, '/explicit/logout');
    assert.equal(overridden.profile, '/auth/me');

    // Subdomain tenancy emits upload_stage_url without a path slug even when auth.tenant is set.
    const subdomainEndpoints = createFilagoEndpoints(
      { ...basePanel, upload_stage_url: '/admin/_uploads/stage' },
      { tenant: { id: 't1', slug: 'acme', name: 'Acme', url: '/admin/acme' } },
    );
    assert.equal(subdomainEndpoints.base, '/admin');
    assert.equal(subdomainEndpoints.schemaEvaluate, '/admin/_schema/evaluate');
    assert.equal(subdomainEndpoints.relationTable, '/admin/_relation/table');
  });

  it('stages uploads with XHR progress reporting and deletes staged uploads', async () => {
    // 1. deleteStagedUpload sends DELETE with URL-encoded token.
    const deleteCalls: Array<{ url: string; method?: string; headers?: HeadersInit }> = [];
    await deleteStagedUpload({
      url: '/admin/acme/_uploads/',
      token: 'up_abc/123+xyz',
      headers: { 'X-XSRF-TOKEN': 'csrf1' },
      fetchImpl: async (url, init) => {
        deleteCalls.push({ url: String(url), method: init?.method, headers: init?.headers });
        return new Response(null, { status: 204 });
      },
    });
    assert.equal(deleteCalls.length, 1);
    assert.equal(deleteCalls[0].method, 'DELETE');
    assert.equal(deleteCalls[0].url, '/admin/acme/_uploads/up_abc%2F123%2Bxyz');

    await assert.rejects(
      () =>
        deleteStagedUpload({
          url: '/admin/_uploads',
          token: 'up_missing',
          fetchImpl: async () => new Response('<html>403</html>', { status: 403 }),
        }),
      /HTTP 403/,
    );

    // 2. stageUpload uses XMLHttpRequest when onProgress is passed and no custom fetchImpl is given.
    const originalXhr = globalThis.XMLHttpRequest;
    const progressValues: number[] = [];
    let openedMethod = '';
    let openedUrl = '';
    const sentHeaders: Record<string, string> = {};

    class FakeXHR {
      status = 0;
      responseText = '';
      upload: { onprogress: ((evt: ProgressEvent) => void) | null } = { onprogress: null };
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      onabort: (() => void) | null = null;

      open(method: string, url: string) {
        openedMethod = method;
        openedUrl = url;
      }
      setRequestHeader(k: string, v: string) {
        sentHeaders[k] = v;
      }
      abort() {
        this.onabort?.();
      }
      send(_body: unknown) {
        this.upload.onprogress?.({
          lengthComputable: true,
          loaded: 25,
          total: 100,
        } as ProgressEvent);
        this.upload.onprogress?.({
          lengthComputable: true,
          loaded: 100,
          total: 100,
        } as ProgressEvent);
        this.status = 201;
        this.responseText = JSON.stringify({
          wire_version: WIRE_VERSION,
          token: 'up_xhr_1',
          meta: { name: 'doc.pdf', size_bytes: 100, mime: 'application/pdf' },
        });
        this.onload?.();
      }
    }

    (globalThis as unknown as { XMLHttpRequest: unknown }).XMLHttpRequest = FakeXHR;
    try {
      const uploaded = await stageUpload({
        url: '/admin/_uploads/stage',
        file: new Blob(['hello'], { type: 'text/plain' }),
        filename: 'doc.pdf',
        headers: { 'X-XSRF-TOKEN': 'tok' },
        onProgress: (pct) => progressValues.push(pct),
      });
      assert.equal(openedMethod, 'POST');
      assert.equal(openedUrl, '/admin/_uploads/stage');
      assert.equal(sentHeaders['X-XSRF-TOKEN'], 'tok');
      assert.equal(uploaded.token, 'up_xhr_1');
      assert.deepEqual(progressValues, [25, 100]);
    } finally {
      (globalThis as unknown as { XMLHttpRequest: unknown }).XMLHttpRequest = originalXhr;
    }

    // 3. stageUpload falls back to fetchImpl when fetchImpl is supplied even with onProgress.
    let usedFetch = false;
    const fetched = await stageUpload({
      url: '/admin/_uploads/stage',
      file: new Blob(['hello']),
      onProgress: () => {},
      fetchImpl: async () => {
        usedFetch = true;
        return new Response(
          JSON.stringify({
            wire_version: WIRE_VERSION,
            token: 'up_fetch_1',
            meta: { name: 'upload.bin', size_bytes: 5, mime: 'application/octet-stream' },
          }),
          { status: 201 },
        );
      },
    });
    assert.equal(usedFetch, true);
    assert.equal(fetched.token, 'up_fetch_1');
  });

  it('delegates navigation via createDefaultRouter across custom, global Inertia, and browser fallback', () => {
    const customCalls: Array<{ fn: string; arg: unknown; opts?: unknown }> = [];
    const custom: FilagoRouter = {
      visit(url, opts) {
        customCalls.push({ fn: 'visit', arg: url, opts });
      },
      reload(opts) {
        customCalls.push({ fn: 'reload', arg: opts });
      },
      prefetch(url) {
        customCalls.push({ fn: 'prefetch', arg: url });
      },
    };

    const customRouter = createDefaultRouter(custom);
    customRouter.visit('/admin/orders', { preserveScroll: true, only: ['table'] });
    customRouter.reload({ only: ['table'] });
    customRouter.prefetch?.('/admin/customers');
    assert.equal(customCalls.length, 3);
    assert.equal(customCalls[0].arg, '/admin/orders');
    assert.deepEqual(customCalls[1].arg, { only: ['table'] });
    assert.equal(customCalls[2].arg, '/admin/customers');

    // Auto-detection of globalThis.__filagoInertiaRouter.
    const globalHolder = globalThis as unknown as {
      __filagoInertiaRouter?: Partial<FilagoRouter>;
      window?: unknown;
    };
    const prevGlobal = globalHolder.__filagoInertiaRouter;
    const prevWindow = globalHolder.window;
    const globalCalls: string[] = [];
    try {
      globalHolder.__filagoInertiaRouter = {
        visit(url) {
          globalCalls.push(`visit:${url}`);
        },
        reload() {
          globalCalls.push('reload');
        },
        prefetch(url) {
          globalCalls.push(`prefetch:${url}`);
        },
      };
      const autoRouter = createDefaultRouter();
      autoRouter.visit('/admin/products');
      autoRouter.reload();
      autoRouter.prefetch?.('/admin/reports');
      assert.deepEqual(globalCalls, [
        'visit:/admin/products',
        'reload',
        'prefetch:/admin/reports',
      ]);

      // Browser window.location fallback when neither custom nor global Inertia router is present.
      delete globalHolder.__filagoInertiaRouter;
      const locCalls: string[] = [];
      globalHolder.window = {
        location: {
          origin: 'https://panel.test',
          assign(u: string) {
            locCalls.push(`assign:${u}`);
          },
          replace(u: string) {
            locCalls.push(`replace:${u}`);
          },
          reload() {
            locCalls.push('reload');
          },
        },
      };
      const fallbackRouter = createDefaultRouter();
      fallbackRouter.visit('/admin/orders', { data: { search: 'acme', page: 2 } });
      fallbackRouter.visit('/admin/orders?tab=paid', { replace: true });
      fallbackRouter.reload();
      fallbackRouter.prefetch?.('/admin/orders');
      assert.deepEqual(locCalls, [
        'assign:/admin/orders?search=acme&page=2',
        'replace:/admin/orders?tab=paid',
        'reload',
      ]);
    } finally {
      if (prevGlobal === undefined) {
        delete globalHolder.__filagoInertiaRouter;
      } else {
        globalHolder.__filagoInertiaRouter = prevGlobal;
      }
      if (prevWindow === undefined) {
        delete globalHolder.window;
      } else {
        globalHolder.window = prevWindow;
      }
    }
  });

  it('subscribes and cleans up custom widget live_events via subscribeChannelEvents', () => {
    const listeners = new Map<string, Array<(payload: unknown) => void>>();
    const stopped: string[] = [];
    const left: string[] = [];

    const channel: EchoChannelLike = {
      listen(event, cb) {
        const list = listeners.get(event) ?? [];
        list.push(cb);
        listeners.set(event, list);
        return this;
      },
      stopListening(event, cb) {
        stopped.push(event);
        if (cb) {
          const list = (listeners.get(event) ?? []).filter((fn) => fn !== cb);
          listeners.set(event, list);
        } else {
          listeners.delete(event);
        }
        return this;
      },
    };

    const echo: EchoLike = {
      private() {
        return channel;
      },
      leave(name) {
        left.push(name);
      },
    };

    const received: Array<{ event: string; payload: unknown }> = [];
    const unsubscribe = subscribeChannelEvents(
      echo,
      'filago.admin.broadcast',
      ['order.created', '.order.created', 'payment.settled', '   '],
      (event, payload) => {
        received.push({ event, payload });
      },
    );

    // Normalized & deduplicated to 2 listeners.
    assert.deepEqual([...listeners.keys()], ['.order.created', '.payment.settled']);
    for (const cb of listeners.get('.order.created') ?? []) {
      cb({ id: 'ord_1' });
    }
    for (const cb of listeners.get('.payment.settled') ?? []) {
      cb({ amount: 4200 });
    }
    assert.deepEqual(received, [
      { event: 'order.created', payload: { id: 'ord_1' } },
      { event: 'payment.settled', payload: { amount: 4200 } },
    ]);

    // Teardown uses stopListening without leaving the shared panel channel.
    unsubscribe();
    assert.deepEqual(stopped, ['.order.created', '.payment.settled']);
    assert.equal(left.length, 0);

    // Fallback to echo.leave when stopListening is not implemented on channel.
    const minimalLeft: string[] = [];
    const minimalEcho: EchoLike = {
      private() {
        return {
          listen() {
            return this;
          },
        };
      },
      leave(name) {
        minimalLeft.push(name);
      },
    };
    const cleanupMinimal = subscribeChannelEvents(
      minimalEcho,
      'filago.admin.custom',
      ['metrics.updated'],
      () => {},
    );
    cleanupMinimal();
    assert.deepEqual(minimalLeft, ['filago.admin.custom']);
  });

  it('settles superseded evaluations and compares with the last evaluated state', async () => {
    const bodies: Array<{ revision: number; prev_state?: unknown }> = [];
    const client = new SchemaEvaluatorClient({
      evaluateUrl: '/admin/_schema/evaluate',
      initialState: { name: '' },
      fetchImpl: async (_url, init) => {
        const body = JSON.parse(String(init?.body)) as { revision: number };
        bodies.push(body);
        return new Response(
          JSON.stringify({ revision: body.revision, state_patch: { slug: 'ab' } }),
        );
      },
    });
    const evaluate = (state: Record<string, unknown>, debounceMs: number) =>
      client.evaluate({
        contextToken: 'tok',
        triggerPath: 'name',
        triggerEvent: 'change',
        state,
        debounceMs,
      });

    const superseded = evaluate({ name: 'a' }, 5);
    const latest = evaluate({ name: 'ab' }, 5);
    assert.equal(await superseded, null);
    assert.ok(await latest);
    await evaluate({ name: 'abc', slug: 'ab' }, 0);

    assert.deepEqual(
      bodies.map((b) => b.prev_state),
      [{ name: '' }, { name: 'ab', slug: 'ab' }],
    );

    const cancelled = evaluate({ name: 'abcd' }, 1000);
    client.cancel();
    assert.equal(await cancelled, null);
  });

  it('removes props that the server patches to null', () => {
    const nodes: SchemaNode[] = [
      { id: 'n', kind: 'text_input', visible: true, props: { prefix: '£', mask: '99' } },
    ];
    const [node] = applyNodePatches(nodes, { n: { props_patch: { prefix: null, mask: '9' } } });
    assert.deepEqual(node.props, { mask: '9' });
  });

  it('keeps widget listeners when the panel subscription is cleaned up', () => {
    const active = new Set<unknown>();
    const left: string[] = [];
    const channel: EchoChannelLike = {
      listen(_event, cb) {
        active.add(cb);
        return this;
      },
      stopListening(_event, cb) {
        active.delete(cb);
        return this;
      },
    };
    const echo: EchoLike = { private: () => channel, leave: (name) => void left.push(name) };
    subscribeChannelEvents(echo, 'panel.admin', ['order.created'], () => {});
    const cleanup = subscribeFilagoReverb(
      echo,
      { panel_channel: 'panel.admin', user_channel: 'user.1' },
      { onResourceChanged: () => {}, onNotificationReceived: () => {} },
    );
    assert.equal(active.size, 3);
    cleanup();
    assert.equal(active.size, 1);
    assert.deepEqual(left, []);
  });
});

describe('isSafeLink', () => {
  it('accepts relative and common URLs and rejects script URLs', () => {
    for (const url of ['/orders', 'orders?a=b:c', '#top', 'https://a.test', 'mailto:a@b.test', 'tel:+44123']) {
      assert.equal(isSafeLink(url), true, url);
    }
    for (const url of ['', '  ', null, undefined, 'javascript:alert(1)', ' JavaScript:alert(1)', 'java\tscript:alert(1)', 'data:text/html,x']) {
      assert.equal(isSafeLink(url), false, String(url));
    }
  });
});
