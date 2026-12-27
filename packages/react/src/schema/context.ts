import { createContext, useContext, useEffect, useRef } from 'react';
import {
  getStatePath,
  type FileMeta,
  type MountFrame,
  type SchemaNode,
  type SelectOption,
} from '@filago/core';

export type UploadHandler = (
  file: File,
  onProgress?: (percent: number) => void,
) => Promise<string | { token: string; meta?: FileMeta }>;

export interface SchemaHandlers {
  onTriggerAction?: (frame: MountFrame) => void;
  onUpload?: UploadHandler;
  onDeleteUpload?: (token: string) => Promise<void> | void;
  uploadPreviewBaseUrl?: string;
  onSearchOptions?: (path: string, search: string) => Promise<SelectOption[]>;
  onValidateWizardStep?: (
    wizardId: string,
    stepIndex: number,
    state: Record<string, unknown>,
  ) => Promise<{ valid: boolean; errors?: Record<string, string[]> }>;
}

/** What the nodes of one rendered schema have in common. */
export interface SchemaContextValue extends SchemaHandlers {
  state: Record<string, unknown>;
  errors: Record<string, string[]>;
  change: (node: SchemaNode, path: string, value: unknown) => void;
  blur: (node: SchemaNode, path: string) => void;
  /** The newest value of a field, for code that continues after a request. */
  currentValue: (path: string) => unknown;
  /** Makes an element id that is unique when a page shows the same schema twice. */
  domId: (id: string) => string;
}

export const SchemaContext = createContext<SchemaContextValue>({
  state: {},
  errors: {},
  change: () => {},
  blur: () => {},
  currentValue: () => undefined,
  domId: (id) => id,
});

export function useSchema(): SchemaContextValue {
  return useContext(SchemaContext);
}

/** Attributes that connect a form control to its label, helper text, and errors. */
export interface ControlProps {
  id: string;
  name: string;
  disabled?: boolean;
  required?: boolean;
  'aria-invalid'?: true;
  'aria-describedby'?: string;
}

/** The state of a form field, and the attributes for its control. */
export function useField(node: SchemaNode) {
  const { state, errors, change, blur, domId } = useSchema();
  const path = node.path ?? node.id;
  const id = domId(node.id);
  const fieldErrors = errors[path] ?? [];
  const describedBy = [node.helper_text && `${id}_hint`, fieldErrors.length > 0 && `${id}_error`];
  const control: ControlProps = {
    id,
    name: path,
    disabled: node.disabled,
    required: node.required,
    'aria-invalid': fieldErrors.length > 0 || undefined,
    'aria-describedby': describedBy.filter(Boolean).join(' ') || undefined,
  };
  return {
    path,
    id,
    control,
    errors: fieldErrors,
    value: getStatePath(state, path),
    readOnly: Boolean(node.props?.read_only),
    set: (value: unknown) => change(node, path, value),
    blur: () => blur(node, path),
  };
}

/** Disables a read-only field. Use it for a control that has no read-only state of its own. */
export function lockReadOnly(node: SchemaNode): SchemaNode {
  return node.props?.read_only ? { ...node, disabled: true } : node;
}

export function stringProp(node: SchemaNode, name: string): string | undefined {
  const value = node.props?.[name];
  return typeof value === 'string' ? value : undefined;
}

export function numberProp(node: SchemaNode, name: string): number | undefined {
  const value = node.props?.[name];
  return typeof value === 'number' ? value : undefined;
}

export function listProp<T>(node: SchemaNode, name: string): T[] {
  const value = node.props?.[name];
  return Array.isArray(value) ? (value as T[]) : [];
}

/** True when one of the state paths belongs to node or to a node inside it. */
function containsPath(node: SchemaNode, paths: string[]): boolean {
  const { path, children = [] } = node;
  return (
    (path !== undefined && paths.some((other) => other === path || other.startsWith(`${path}.`))) ||
    children.some((child) => containsPath(child, paths))
  );
}

export function useHasErrors(): (node: SchemaNode) => boolean {
  const paths = Object.keys(useSchema().errors);
  return (node) => containsPath(node, paths);
}

/**
 * Calls onReveal with the first node that gets a new error, so that a closed tab, step, or
 * section can open. Nothing happens when the node with the index current has a new error too.
 */
export function useRevealErrors(
  nodes: SchemaNode[],
  current: number,
  onReveal: (index: number) => void,
): void {
  const { errors } = useSchema();
  const knownRef = useRef<string[]>([]);
  useEffect(() => {
    const paths = Object.keys(errors);
    const added = paths.filter((path) => !knownRef.current.includes(path));
    knownRef.current = paths;
    if (added.length === 0 || (nodes[current] && containsPath(nodes[current], added))) return;
    const index = nodes.findIndex((node) => containsPath(node, added));
    if (index >= 0) onReveal(index);
    // Only a change of the errors can reveal a node.
  }, [errors]);
}
