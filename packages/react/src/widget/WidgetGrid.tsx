import React from 'react';
import type { ChartPayload, StatItem, TablePayload, WidgetPayload } from '@filago/core';
import { useFilagoRegistry } from '../registry.js';
import { TableRenderer } from '../table/TableRenderer.js';

export interface WidgetGridProps {
  widgets: WidgetPayload[];
}

export function WidgetGrid({ widgets }: WidgetGridProps) {
  const registry = useFilagoRegistry();
  if (!widgets || widgets.length === 0) return null;

  return (
    <div
      className="fg-widget-grid"
      style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(12, minmax(0, 1fr))',
        gap: '1rem',
        marginBottom: '1.5rem',
      }}
    >
      {widgets.map((w) => {
        const span = w.column_span?.lg ?? w.column_span?.md ?? w.column_span?.default ?? 12;
        return (
          <section
            key={w.id}
            style={{ gridColumn: `span ${Math.min(12, Math.max(1, span))} / span ${Math.min(12, Math.max(1, span))}` }}
            aria-label={w.heading ?? w.id}
          >
            {w.kind === 'stats_overview' && (
              <div style={{ display: 'grid', gridTemplateColumns: 'repeat(auto-fit, minmax(12rem, 1fr))', gap: '1rem' }}>
                {((w.data as StatItem[] | undefined) ?? []).map((stat, idx) => (
                  <div key={`${stat.label}-${idx}`} className="fg-fo-section">
                    <div style={{ fontSize: '0.8125rem', opacity: 0.75 }}>{stat.label}</div>
                    <div style={{ fontSize: '1.75rem', fontWeight: 700, marginTop: '0.25rem' }}>
                      {stat.value}
                    </div>
                    {stat.description && (
                      <div style={{ fontSize: '0.75rem', marginTop: '0.25rem', opacity: 0.8 }}>
                        {stat.description}
                      </div>
                    )}
                  </div>
                ))}
              </div>
            )}

            {w.kind === 'chart' && (
              <div className="fg-fo-section">
                {w.heading && <h3 style={{ margin: '0 0 0.75rem', fontSize: '1rem' }}>{w.heading}</h3>}
                <div data-chart-type={(w.data as ChartPayload | undefined)?.type ?? 'line'}>
                  {((w.data as ChartPayload | undefined)?.datasets ?? []).map((ds) => (
                    <div key={ds.label} style={{ fontSize: '0.875rem' }}>
                      <strong>{ds.label}:</strong> {ds.data.join(', ')}
                    </div>
                  ))}
                </div>
              </div>
            )}

            {w.kind === 'table' && w.data ? (
              <div>
                {w.heading && <h3 style={{ margin: '0 0 0.5rem', fontSize: '1rem' }}>{w.heading}</h3>}
                <TableRenderer table={w.data as TablePayload} />
              </div>
            ) : null}

            {w.kind === 'custom' && w.component ? (
              (() => {
                const CustomComp = registry.widgets[w.component];
                return CustomComp ? <CustomComp widget={w} /> : null;
              })()
            ) : null}
          </section>
        );
      })}
    </div>
  );
}
