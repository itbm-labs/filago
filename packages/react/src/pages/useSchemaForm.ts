import { useEffect, useMemo, useRef, useState } from 'react';
import {
  SchemaEvaluatorClient,
  applyNodePatches,
  applyStatePatch,
  csrfHeaders,
  type ActionOutcome,
  type SchemaNode,
  type SchemaPayload,
} from '@filago/core';
import type { SchemaRendererProps } from '../schema/SchemaRenderer.js';
import { errorText } from '../i18n.js';
import { failureMessage, requestJson, type PageResponseBody, type PanelPage } from './support.js';

export interface SchemaFormOptions {
  /** State of a form that has no schema. */
  initialState?: Record<string, unknown>;
  initialErrors?: Record<string, string[]>;
}

/**
 * State of a page form, with live fields, option search, wizard steps, uploads, and submit.
 * The schema of the page replaces the state when it changes, unless the user has changes
 * that are not saved.
 */
export function useSchemaForm(
  { t, endpoints, uploads, uploading }: PanelPage,
  schema: SchemaPayload | undefined,
  { initialState = {}, initialErrors = {} }: SchemaFormOptions = {},
) {
  const [state, setState] = useState<Record<string, unknown>>(schema?.state ?? initialState);
  const [nodes, setNodes] = useState<SchemaNode[]>(schema?.nodes ?? []);
  const [errors, setErrors] = useState(initialErrors);
  const [announcements, setAnnouncements] = useState<string[]>([]);
  const [formError, setFormError] = useState('');
  const [submitting, setSubmitting] = useState(false);
  const [isDirty, setIsDirty] = useState(false);

  // The evaluator lives as long as the page, so it uses the first schema of the page.
  const initialSchemaRef = useRef(schema);
  const evaluator = useMemo(
    () =>
      new SchemaEvaluatorClient(
        {
          evaluateUrl: endpoints.schemaEvaluate,
          optionsUrl: endpoints.schemaOptions,
          validateStepUrl: endpoints.schemaValidateStep,
          headers: csrfHeaders(),
          initialState: initialSchemaRef.current?.state,
        },
        initialSchemaRef.current?.revision ?? 1,
      ),
    [endpoints.schemaEvaluate, endpoints.schemaOptions, endpoints.schemaValidateStep],
  );
  useEffect(() => () => evaluator.cancel(), [evaluator]);

  /** Shows the form as the server sent it. */
  const reset = () => {
    setState(schema?.state ?? initialState);
    setNodes(schema?.nodes ?? []);
    setErrors({});
    setFormError('');
    setIsDirty(false);
    evaluator.resetState(schema?.state);
  };

  const shownSchemaRef = useRef(schema);
  useEffect(() => {
    if (schema === shownSchemaRef.current) return;
    shownSchemaRef.current = schema;
    if (!isDirty) reset();
  });

  const contextToken = schema?.context_token;

  const evaluateLive = (path: string, node: SchemaNode, nextState: Record<string, unknown>) => {
    if (!node.live || !contextToken) return;
    const event = node.live.mode === 'blur' ? 'blur' : 'change';
    evaluator
      .evaluate({
        contextToken,
        triggerPath: path,
        triggerEvent: event,
        dirtyPaths: [path],
        state: nextState,
        debounceMs: event === 'blur' ? 0 : (node.live.debounce_ms ?? 0),
      })
      .then((resp) => {
        if (!resp) return;
        setFormError('');
        setState((prev) => applyStatePatch(prev, resp.state_patch));
        setNodes((prev) => applyNodePatches(prev, resp.node_patches));
        if (resp.errors) setErrors((prev) => ({ ...prev, ...resp.errors }));
        if (resp.a11y_announcements) setAnnouncements(resp.a11y_announcements);
      })
      .catch((err: unknown) => setFormError(errorText(t, err)));
  };

  const changeField = (path: string, value: unknown, node?: SchemaNode, nextState?: Record<string, unknown>) => {
    const next = nextState ?? { ...state, [path]: value };
    setState(next);
    setIsDirty(true);
    setErrors(({ [path]: _fixed, ...rest }) => rest);
    if (node && node.live?.mode !== 'blur') evaluateLive(path, node, next);
  };

  /** Applies the changes of an action to the form, for example after "create option". */
  const applyOutcome = (outcome: ActionOutcome) => {
    if (outcome.parent_state_patch) {
      setState((prev) => applyStatePatch(prev, outcome.parent_state_patch));
      setIsDirty(true);
    }
    setNodes((prev) => applyNodePatches(prev, outcome.parent_node_patches));
    if (outcome.type === 'redirect') setIsDirty(false);
  };

  /**
   * Sends the form. It shows the errors in the form, and resolves to the response body only
   * after a success. The state in the response has the final paths of uploaded files.
   */
  const send = async (
    url: string,
    method: string,
    csrfToken?: string,
  ): Promise<PageResponseBody | null> => {
    if (submitting || uploading) return null;
    setFormError('');
    setSubmitting(true);
    try {
      const { res, body } = await requestJson(url, method, { state }, csrfToken);
      const fieldErrors = body.errors ?? {};
      if (res.ok) {
        const saved = body.state;
        if (saved) setState((prev) => ({ ...prev, ...saved }));
        setErrors({});
        setIsDirty(false);
        return body;
      }
      setErrors(fieldErrors);
      if (Object.keys(fieldErrors).length === 0) setFormError(failureMessage(t, res, body));
    } catch (err) {
      setFormError(errorText(t, err));
    } finally {
      setSubmitting(false);
    }
    return null;
  };

  const rendererProps: SchemaRendererProps = {
    ...uploads,
    nodes,
    state,
    errors,
    announcements,
    onChange: (path, value, nextState, node) => changeField(path, value, node, nextState),
    onBlur: (path, node, currentState) => {
      if (node.live?.mode === 'blur') evaluateLive(path, node, currentState);
    },
    ...(contextToken && {
      onSearchOptions: (path, search) => evaluator.searchOptions(contextToken, path, search, state),
      onValidateWizardStep: (wizardId, stepIndex, stepState) =>
        evaluator.validateWizardStep({ contextToken, wizardId, stepIndex, state: stepState }),
    }),
  };

  return {
    state,
    errors,
    formError,
    setFormError,
    /** True while the form cannot be sent. */
    submitting: submitting || uploading,
    isDirty,
    changeField,
    markSaved: () => setIsDirty(false),
    reset,
    applyOutcome,
    send,
    rendererProps,
  };
}
