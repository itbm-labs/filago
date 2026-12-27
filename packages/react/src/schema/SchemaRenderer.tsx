import React, { useEffect, useId, useRef } from 'react';
import { getStatePath, setStatePath, type SchemaNode } from '@filago/core';
import { resolveColumns } from '../utils/grid.js';
import { SchemaContext, type SchemaHandlers } from './context.js';
import { NodeGrid } from './NodeView.js';

export interface SchemaRendererProps extends SchemaHandlers {
  nodes: SchemaNode[];
  state: Record<string, unknown>;
  errors?: Record<string, string[]>;
  /** Changes that a screen reader tells the user, for example a field that became visible. */
  announcements?: string[];
  onChange?: (
    path: string,
    value: unknown,
    nextState: Record<string, unknown>,
    node: SchemaNode,
  ) => void;
  onBlur?: (path: string, node: SchemaNode, state: Record<string, unknown>) => void;
}

const PAGE_COLUMNS = resolveColumns({ default: 12 });

/** Shows a form, an infolist, or a filter form from the nodes that the server evaluated. */
export function SchemaRenderer({
  nodes,
  state,
  errors = {},
  announcements = [],
  onChange,
  onBlur,
  ...handlers
}: SchemaRendererProps) {
  const scope = useId();
  // Has the changes of the current event too, which the state prop gets with the next render.
  const stateRef = useRef(state);
  useEffect(() => {
    stateRef.current = state;
  });
  return (
    <SchemaContext.Provider
      value={{
        ...handlers,
        state,
        errors,
        change: (node, path, value) => {
          stateRef.current = setStatePath(stateRef.current, path, value);
          onChange?.(path, value, stateRef.current, node);
        },
        blur: (node, path) => onBlur?.(path, node, stateRef.current),
        currentValue: (path) => getStatePath(stateRef.current, path),
        domId: (id) => `${scope}${id}`,
      }}
    >
      <div role="status" aria-live="polite" className="fg-sr-only">
        {announcements.join(' ')}
      </div>
      <NodeGrid nodes={nodes ?? []} columns={PAGE_COLUMNS} fullSpan />
    </SchemaContext.Provider>
  );
}
