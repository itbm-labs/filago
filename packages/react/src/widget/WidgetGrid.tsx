import React, { useEffect } from 'react';
import {
  subscribeChannelEvents,
  type ChartDataset,
  type ChartPayload,
  type EchoLike,
  type StatItem,
  type TablePayload,
  type WidgetPayload,
} from '@filago/core';
import { useFilagoRegistry, useFilagoRouter } from '../registry.js';
import { TableRenderer } from '../table/TableRenderer.js';
import { FilagoIcon } from '../components/Icon.js';
import {
  parsePollIntervalMs,
  resolveColumnSpanStyle,
  semanticColorSolid,
  semanticColorText,
} from '../utils/helpers.js';

export interface WidgetGridProps {
  widgets: WidgetPayload[];
  reverbChannel?: string;
  onReloadWidget?: (widgetId: string) => void;
}

const CHART_PALETTE = [
  'var(--fg-success-500)',
  'var(--fg-info-500)',
  'var(--fg-primary-500)',
  'var(--fg-danger-500)',
  '#8b5cf6',
  '#14b8a6',
  '#ec4899',
];

function datasetColor(ds: ChartDataset | undefined, idx: number): string {
  const raw = ds?.color || ds?.border_color || ds?.background_color;
  if (raw) return semanticColorSolid(raw);
  return CHART_PALETTE[idx % CHART_PALETTE.length];
}

function Sparkline({ data, color }: { data: number[]; color?: string }) {
  if (data.length < 2) return null;
  const w = 140;
  const h = 34;
  const min = Math.min(...data);
  const max = Math.max(...data);
  const span = max - min || 1;
  const pts = data.map((v, i) => {
    const x = (i / (data.length - 1)) * w;
    const y = h - 3 - ((v - min) / span) * (h - 6);
    return `${x.toFixed(1)},${y.toFixed(1)}`;
  });
  const stroke = semanticColorSolid(color);
  const areaPts = `0,${h} ${pts.join(' ')} ${w},${h}`;

  return (
    <svg
      viewBox={`0 0 ${w} ${h}`}
      width="100%"
      height={h}
      className="fg-stat-sparkline"
      aria-hidden="true"
    >
      <polygon points={areaPts} fill={stroke} fillOpacity={0.14} />
      <polyline
        fill="none"
        stroke={stroke}
        strokeWidth={2}
        strokeLinecap="round"
        strokeLinejoin="round"
        points={pts.join(' ')}
      />
    </svg>
  );
}

function polarToCartesian(cx: number, cy: number, r: number, angleDeg: number) {
  const rad = ((angleDeg - 90) * Math.PI) / 180;
  return {
    x: cx + r * Math.cos(rad),
    y: cy + r * Math.sin(rad),
  };
}

function buildArcSlicePath(
  cx: number,
  cy: number,
  outerR: number,
  innerR: number,
  startAngle: number,
  endAngle: number,
): string {
  const largeArc = endAngle - startAngle > 180 ? 1 : 0;
  const p1 = polarToCartesian(cx, cy, outerR, startAngle);
  const p2 = polarToCartesian(cx, cy, outerR, endAngle);
  if (innerR <= 0) {
    return [
      `M ${cx.toFixed(2)} ${cy.toFixed(2)}`,
      `L ${p1.x.toFixed(2)} ${p1.y.toFixed(2)}`,
      `A ${outerR} ${outerR} 0 ${largeArc} 1 ${p2.x.toFixed(2)} ${p2.y.toFixed(2)}`,
      'Z',
    ].join(' ');
  }
  const p3 = polarToCartesian(cx, cy, innerR, endAngle);
  const p4 = polarToCartesian(cx, cy, innerR, startAngle);
  return [
    `M ${p1.x.toFixed(2)} ${p1.y.toFixed(2)}`,
    `A ${outerR} ${outerR} 0 ${largeArc} 1 ${p2.x.toFixed(2)} ${p2.y.toFixed(2)}`,
    `L ${p3.x.toFixed(2)} ${p3.y.toFixed(2)}`,
    `A ${innerR} ${innerR} 0 ${largeArc} 0 ${p4.x.toFixed(2)} ${p4.y.toFixed(2)}`,
    'Z',
  ].join(' ');
}

function SvgChart({ chart, title }: { chart: ChartPayload; title: string }) {
  const datasets = chart.datasets ?? [];
  const labels = chart.labels ?? [];
  const type = chart.type ?? 'line';
  const [hovered, setHovered] = React.useState<{
    label: string;
    series?: string;
    value: string;
    color: string;
  } | null>(null);

  // Pie / Doughnut chart
  if (type === 'pie' || type === 'doughnut') {
    const first = datasets[0];
    const values = (first?.data ?? []).map((n) => Math.max(0, Number(n) || 0));
    const total = values.reduce((acc, v) => acc + v, 0);
    const cx = 110;
    const cy = 105;
    const outerR = 86;
    const innerR = type === 'doughnut' ? 50 : 0;

    let angle = 0;
    return (
      <div className="fg-chart-pie-wrap" data-chart-type={type}>
        <div style={{ position: 'relative' }}>
          <svg viewBox="0 0 220 210" width={220} height={210} role="img" aria-label={title}>
            {total <= 0 ? (
              <circle cx={cx} cy={cy} r={outerR} fill="var(--fg-surface-muted)" />
            ) : values.filter((v) => v > 0).length === 1 ? (
              (() => {
                const idx = values.findIndex((v) => v > 0);
                const fill = CHART_PALETTE[idx % CHART_PALETTE.length];
                return (
                  <g>
                    <circle
                      cx={cx}
                      cy={cy}
                      r={outerR}
                      fill={fill}
                      onMouseEnter={() =>
                        setHovered({
                          label: labels[idx] ?? `Item ${idx + 1}`,
                          value: `${values[idx]} (100%)`,
                          color: fill,
                        })
                      }
                      onMouseLeave={() => setHovered(null)}
                    >
                      <title>{`${labels[idx] ?? idx}: ${values[idx]} (100%)`}</title>
                    </circle>
                    {innerR > 0 && <circle cx={cx} cy={cy} r={innerR} fill="var(--fg-surface)" />}
                  </g>
                );
              })()
            ) : (
              values.map((val, idx) => {
                if (val <= 0) return null;
                const sweep = (val / total) * 360;
                const start = angle;
                const end = angle + sweep;
                angle = end;
                const pct = ((val / total) * 100).toFixed(1);
                const fill = CHART_PALETTE[idx % CHART_PALETTE.length];
                return (
                  <path
                    key={`${labels[idx] ?? idx}-${idx}`}
                    d={buildArcSlicePath(cx, cy, outerR, innerR, start, end)}
                    fill={fill}
                    stroke="var(--fg-surface)"
                    strokeWidth={1.5}
                    style={{ cursor: 'pointer' }}
                    onMouseEnter={() =>
                      setHovered({
                        label: labels[idx] ?? `Slice ${idx + 1}`,
                        value: `${val} (${pct}%)`,
                        color: fill,
                      })
                    }
                    onMouseLeave={() => setHovered(null)}
                  >
                    <title>{`${labels[idx] ?? `Slice ${idx + 1}`}: ${val} (${pct}%)`}</title>
                  </path>
                );
              })
            )}
            {type === 'doughnut' && (
              <text
                x={cx}
                y={cy + 5}
                textAnchor="middle"
                fill="var(--fg-text)"
                fontSize="16"
                fontWeight="700"
              >
                {total}
              </text>
            )}
          </svg>
          {hovered && (
            <div className="fg-chart-tooltip" role="status">
              <span className="fg-color-dot" style={{ backgroundColor: hovered.color }} />
              <span>{hovered.label}:</span>
              <strong>{hovered.value}</strong>
            </div>
          )}
        </div>

        <ul className="fg-chart-pie-legend">
          {values.map((val, idx) => {
            const pct = total > 0 ? ((val / total) * 100).toFixed(0) : '0';
            return (
              <li key={`${labels[idx] ?? idx}-${idx}`} className="fg-chart-legend-item">
                <span
                  className="fg-color-dot"
                  style={{ backgroundColor: CHART_PALETTE[idx % CHART_PALETTE.length] }}
                />
                <span>{labels[idx] ?? `Item ${idx + 1}`}</span>
                <strong style={{ marginInlineStart: 'auto' }}>
                  {val} ({pct}%)
                </strong>
              </li>
            );
          })}
        </ul>
      </div>
    );
  }

  // Cartesian charts: line, area, bar
  const width = 480;
  const height = 210;
  const padL = 44;
  const padR = 16;
  const padT = 16;
  const padB = 30;
  const plotW = width - padL - padR;
  const plotH = height - padT - padB;

  const allValues = datasets.flatMap((ds) => ds.data ?? []);
  const minVal = Math.min(0, ...allValues);
  const maxVal = Math.max(1, ...allValues);
  const range = maxVal - minVal || 1;
  const pointCount = Math.max(labels.length, ...datasets.map((d) => d.data?.length ?? 0), 1);

  const yFor = (v: number) => padT + plotH - ((v - minVal) / range) * plotH;
  const ticks = 4;
  const gridLines = Array.from({ length: ticks + 1 }, (_, i) => {
    const ratio = i / ticks;
    const val = minVal + range * (1 - ratio);
    const y = padT + plotH * ratio;
    return { y, label: Number.isInteger(val) ? String(val) : val.toFixed(1) };
  });

  return (
    <div data-chart-type={type} style={{ position: 'relative' }}>
      {hovered && (
        <div className="fg-chart-tooltip" role="status">
          <span className="fg-color-dot" style={{ backgroundColor: hovered.color }} />
          {hovered.series && <span>{hovered.series} · </span>}
          <span>{hovered.label}:</span>
          <strong>{hovered.value}</strong>
        </div>
      )}
      <svg
        viewBox={`0 0 ${width} ${height}`}
        width="100%"
        height="auto"
        style={{ display: 'block', maxHeight: '15rem' }}
        role="img"
        aria-label={title}
      >
        {/* Gridlines & Y-axis ticks */}
        {gridLines.map((g, i) => (
          <g key={i}>
            <line
              x1={padL}
              y1={g.y}
              x2={width - padR}
              y2={g.y}
              stroke="var(--fg-border)"
              strokeDasharray={i === ticks ? undefined : '3 3'}
            />
            <text
              x={padL - 6}
              y={g.y + 4}
              textAnchor="end"
              fill="var(--fg-text-muted)"
              fontSize="10"
            >
              {g.label}
            </text>
          </g>
        ))}

        {type === 'bar' ? (
          (() => {
            const groupW = plotW / pointCount;
            const innerW = groupW * 0.76;
            const barW = Math.max(4, innerW / Math.max(1, datasets.length));
            const baseY = yFor(0);
            return datasets.map((ds, dsIdx) => {
              const color = datasetColor(ds, dsIdx);
              return (
                <g key={ds.label || dsIdx}>
                  {(ds.data ?? []).map((val, idx) => {
                    const x = padL + idx * groupW + (groupW - innerW) / 2 + dsIdx * barW;
                    const y = yFor(val);
                    const rectY = Math.min(y, baseY);
                    const rectH = Math.max(2, Math.abs(baseY - y));
                    return (
                      <rect
                        key={idx}
                        x={x}
                        y={rectY}
                        width={Math.max(2, barW - 2)}
                        height={rectH}
                        rx={3}
                        fill={color}
                        style={{ cursor: 'pointer' }}
                        onMouseEnter={() =>
                          setHovered({
                            series: ds.label,
                            label: labels[idx] ?? String(idx + 1),
                            value: String(val),
                            color,
                          })
                        }
                        onMouseLeave={() => setHovered(null)}
                      >
                        <title>{`${ds.label} (${labels[idx] ?? idx}): ${val}`}</title>
                      </rect>
                    );
                  })}
                </g>
              );
            });
          })()
        ) : (
          datasets.map((ds, dsIdx) => {
            const color = datasetColor(ds, dsIdx);
            const data = ds.data ?? [];
            const coords = data.map((val, idx) => {
              const x =
                pointCount === 1
                  ? padL + plotW / 2
                  : padL + (idx / (pointCount - 1)) * plotW;
              return { x, y: yFor(val), val, idx };
            });
            const poly = coords.map((c) => `${c.x.toFixed(1)},${c.y.toFixed(1)}`).join(' ');
            const baselineY = yFor(minVal);
            const areaPoly =
              coords.length > 0
                ? `${coords[0].x.toFixed(1)},${baselineY.toFixed(1)} ${poly} ${coords[coords.length - 1].x.toFixed(1)},${baselineY.toFixed(1)}`
                : '';

            return (
              <g key={ds.label || dsIdx}>
                {type === 'area' && areaPoly && (
                  <polygon points={areaPoly} fill={color} fillOpacity={0.18} />
                )}
                {coords.length > 1 && (
                  <polyline
                    fill="none"
                    stroke={color}
                    strokeWidth={2.5}
                    strokeLinecap="round"
                    strokeLinejoin="round"
                    points={poly}
                  />
                )}
                {coords.map((pt) => (
                  <circle
                    key={pt.idx}
                    cx={pt.x}
                    cy={pt.y}
                    r={4}
                    fill={color}
                    stroke="var(--fg-surface)"
                    strokeWidth={1.5}
                    style={{ cursor: 'pointer' }}
                    onMouseEnter={() =>
                      setHovered({
                        series: ds.label,
                        label: labels[pt.idx] ?? String(pt.idx + 1),
                        value: String(pt.val),
                        color,
                      })
                    }
                    onMouseLeave={() => setHovered(null)}
                  >
                    <title>{`${ds.label} (${labels[pt.idx] ?? pt.idx}): ${pt.val}`}</title>
                  </circle>
                ))}
              </g>
            );
          })
        )}

        {/* X-axis category labels */}
        {labels.map((lbl, idx) => {
          const step = Math.max(1, Math.ceil(labels.length / 8));
          if (idx % step !== 0 && idx !== labels.length - 1) return null;
          const x =
            type === 'bar'
              ? padL + (idx + 0.5) * (plotW / pointCount)
              : pointCount === 1
                ? padL + plotW / 2
                : padL + (idx / (pointCount - 1)) * plotW;
          return (
            <text
              key={`${lbl}-${idx}`}
              x={x}
              y={height - 8}
              textAnchor="middle"
              fill="var(--fg-text-muted)"
              fontSize="10"
            >
              {lbl}
            </text>
          );
        })}
      </svg>

      {datasets.length > 0 && (
        <div className="fg-chart-legend">
          {datasets.map((ds, idx) => (
            <span key={`${ds.label}-${idx}`} className="fg-chart-legend-item">
              <span className="fg-color-dot" style={{ backgroundColor: datasetColor(ds, idx) }} />
              <span>{ds.label}</span>
            </span>
          ))}
        </div>
      )}
    </div>
  );
}

function WidgetCard({
  widget: w,
  reverbChannel,
  onReloadWidget,
}: {
  widget: WidgetPayload;
  reverbChannel?: string;
  onReloadWidget?: (widgetId: string) => void;
}) {
  const registry = useFilagoRegistry();
  const router = useFilagoRouter();

  const triggerReload = () => {
    if (onReloadWidget) onReloadWidget(w.id);
    else router.reload({ only: [w.id, 'widgets'], preserveState: true, preserveScroll: true });
  };

  // Honor widget.poll_interval
  useEffect(() => {
    const ms = parsePollIntervalMs(w.poll_interval);
    if (!ms) return;
    const timer = setInterval(triggerReload, ms);
    return () => clearInterval(timer);
  }, [w.poll_interval, w.id]);

  // Honor widget.live_events via Reverb private channel subscription
  useEffect(() => {
    if (!w.live_events || w.live_events.length === 0 || !reverbChannel) return;
    const echo = (globalThis as { Echo?: EchoLike }).Echo;
    if (!echo) return;
    return subscribeChannelEvents(echo, reverbChannel, w.live_events, () => {
      triggerReload();
    });
  }, [w.live_events, reverbChannel, w.id]);

  const spanStyle = resolveColumnSpanStyle(
    w.column_span ?? { default: 12 },
    12,
  );

  // Skeleton fallback for deferred widgets still hydrating
  if (w.defer && (w.data === undefined || w.data === null)) {
    return (
      <section style={spanStyle} aria-label={w.heading ?? w.id} aria-busy="true">
        <div className="fg-fo-section fg-widget-skeleton">
          {w.heading && <h3 style={{ margin: '0 0 0.75rem', fontSize: '1rem' }}>{w.heading}</h3>}
          <div className="fg-skeleton-line" style={{ width: '40%', height: '0.85rem' }} />
          <div className="fg-skeleton-line" style={{ width: '75%', height: '1.75rem', marginTop: '0.75rem' }} />
          <div className="fg-skeleton-line" style={{ width: '55%', height: '0.75rem', marginTop: '0.5rem' }} />
        </div>
      </section>
    );
  }

  return (
    <section style={spanStyle} aria-label={w.heading ?? w.id}>
      {w.kind === 'stats_overview' && (
        <div className="fg-stats-grid">
          {((w.data as StatItem[] | undefined) ?? []).map((stat, idx) => {
            const cardBody = (
              <>
                <div className="fg-stat-header">
                  <span className="fg-stat-label">{stat.label}</span>
                  {stat.icon && (
                    <span
                      className="fg-stat-icon"
                      style={{ color: semanticColorText(stat.color ?? 'primary') }}
                    >
                      <FilagoIcon name={stat.icon} size={20} />
                    </span>
                  )}
                </div>
                <div
                  className="fg-stat-value"
                  style={{ color: stat.color ? semanticColorText(stat.color) : undefined }}
                >
                  {stat.value}
                </div>
                {stat.description && (
                  <div
                    className="fg-stat-desc"
                    style={{
                      color: semanticColorText(stat.description_color ?? stat.color),
                    }}
                  >
                    {stat.description_icon && (
                      <FilagoIcon name={stat.description_icon} size={14} />
                    )}
                    <span>{stat.description}</span>
                  </div>
                )}
                {stat.chart && stat.chart.length > 1 && (
                  <Sparkline data={stat.chart} color={stat.color ?? stat.description_color} />
                )}
              </>
            );

            if (stat.url) {
              return (
                <a
                  key={`${stat.label}-${idx}`}
                  href={stat.url}
                  className="fg-fo-section fg-stat-card fg-stat-link"
                  onClick={(e) => {
                    if (!e.metaKey && !e.ctrlKey && e.button === 0) {
                      e.preventDefault();
                      router.visit(stat.url!);
                    }
                  }}
                >
                  {cardBody}
                </a>
              );
            }

            return (
              <div key={`${stat.label}-${idx}`} className="fg-fo-section fg-stat-card">
                {cardBody}
              </div>
            );
          })}
        </div>
      )}

      {w.kind === 'chart' && (() => {
        const chart = w.data as ChartPayload | undefined;
        return (
          <div className="fg-fo-section" style={{ height: '100%' }}>
            {w.heading && <h3 style={{ margin: '0 0 0.75rem', fontSize: '1rem' }}>{w.heading}</h3>}
            {chart ? (
              <SvgChart chart={chart} title={w.heading ?? w.id} />
            ) : (
              <p style={{ opacity: 0.7, fontSize: '0.875rem', margin: 0 }}>No chart data.</p>
            )}
          </div>
        );
      })()}

      {w.kind === 'table' && w.data ? (
        <div>
          {w.heading && <h3 style={{ margin: '0 0 0.5rem', fontSize: '1rem' }}>{w.heading}</h3>}
          <TableRenderer table={w.data as TablePayload} onPoll={triggerReload} />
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
}

export function WidgetGrid({ widgets, reverbChannel, onReloadWidget }: WidgetGridProps) {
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
      {widgets.map((w) => (
        <WidgetCard
          key={w.id}
          widget={w}
          reverbChannel={reverbChannel}
          onReloadWidget={onReloadWidget}
        />
      ))}
    </div>
  );
}
