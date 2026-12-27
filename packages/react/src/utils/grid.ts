import type React from 'react';
import type { ResponsiveSpan } from '@filago/core';

const BREAKPOINTS = ['default', 'sm', 'md', 'lg', 'xl'] as const;

/** A number of columns for each breakpoint. */
export type GridColumns = Record<(typeof BREAKPOINTS)[number], number>;

export interface GridProps {
  className: string;
  style: React.CSSProperties;
}

/** Fills the breakpoints that are not set with the value of the next smaller one. */
export function resolveColumns(span?: ResponsiveSpan, fallback = 1): GridColumns {
  let current = fallback;
  const resolve = (breakpoint: keyof ResponsiveSpan) => {
    const value = Math.round(span?.[breakpoint] ?? 0);
    if (value > 0) current = Math.min(12, value);
    return current;
  };
  return Object.fromEntries(BREAKPOINTS.map((key) => [key, resolve(key)])) as GridColumns;
}

/** The class and style of a grid. The `.fg-grid` class picks the number of the screen size. */
export function gridProps(columns: GridColumns): GridProps {
  return { className: 'fg-grid', style: breakpointStyle('--fg-cols', (key) => columns[key]) };
}

/** The class and style of an item in a grid with the given columns. */
export function gridItemProps(span: ResponsiveSpan | undefined, columns: GridColumns): GridProps {
  const spans = resolveColumns(span);
  return {
    className: 'fg-grid-item',
    style: breakpointStyle('--fg-span', (key) =>
      spans[key] >= columns[key] ? '1 / -1' : `span ${spans[key]}`,
    ),
  };
}

function breakpointStyle(
  name: string,
  valueOf: (key: keyof GridColumns) => string | number,
): React.CSSProperties {
  return Object.fromEntries(
    BREAKPOINTS.map((key) => [key === 'default' ? name : `${name}-${key}`, valueOf(key)]),
  );
}
