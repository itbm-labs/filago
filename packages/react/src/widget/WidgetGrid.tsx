import React, { useEffect } from 'react';
import {
  subscribeChannelEvents,
  type ChartPayload,
  type EchoLike,
  type StatItem,
  type TablePayload,
  type WidgetPayload,
} from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { SpaLink } from '../components/primitives.js';
import { useTranslate } from '../i18n.js';
import { useFilagoRegistry, useFilagoRouter } from '../registry.js';
import { TableRenderer } from '../table/TableRenderer.js';
import { gridItemProps, gridProps, resolveColumns } from '../utils/grid.js';
import { semanticColorText } from '../utils/helpers.js';
import { useLatest, usePolling } from '../utils/hooks.js';
import { Sparkline, SvgChart } from './charts.js';

export interface WidgetGridProps {
  widgets: WidgetPayload[];
  reverbChannel?: string;
  onReloadWidget?: (widgetId: string) => void;
}

/** Page props that carry widgets on dashboards, resource pages, and custom pages. */
const WIDGET_PROPS = ['widgets', 'header_widgets', 'footer_widgets'];

function WidgetCard({
  widget,
  reverbChannel,
  onReloadWidget,
}: {
  widget: WidgetPayload;
  reverbChannel?: string;
  onReloadWidget?: (widgetId: string) => void;
}) {
  const router = useFilagoRouter();
  const reload = () => {
    if (onReloadWidget) {
      onReloadWidget(widget.id);
      return;
    }
    const only = widget.defer ? [`widget_${widget.id}`] : WIDGET_PROPS;
    router.reload({ only, preserveState: true, preserveScroll: true });
  };
  usePolling(widget.poll_interval, reload);

  const reloadRef = useLatest(reload);
  const liveEvents = (widget.live_events ?? []).join('\n');
  useEffect(() => {
    const echo = (globalThis as { Echo?: EchoLike }).Echo;
    if (!liveEvents || !reverbChannel || !echo) return;
    return subscribeChannelEvents(echo, reverbChannel, liveEvents.split('\n'), () =>
      reloadRef.current(),
    );
  }, [liveEvents, reverbChannel, reloadRef]);

  return (
    <section
      {...gridItemProps(widget.column_span ?? { default: 12 }, GRID_COLUMNS)}
      aria-label={widget.heading ?? widget.id}
      aria-busy={widget.loading}
    >
      <WidgetBody widget={widget} onReload={reload} />
    </section>
  );
}

function WidgetHeading({ widget: { heading } }: { widget: WidgetPayload }) {
  return heading ? <h3 className="fg-widget-heading">{heading}</h3> : null;
}

function WidgetBody({ widget, onReload }: { widget: WidgetPayload; onReload: () => void }) {
  const t = useTranslate();
  const registry = useFilagoRegistry();

  if (widget.loading) {
    return (
      <div className="fg-fo-section fg-widget-skeleton">
        <WidgetHeading widget={widget} />
        <div className="fg-skeleton-line" style={{ width: '40%', height: '0.85rem' }} />
        <div className="fg-skeleton-line" style={{ width: '75%', height: '1.75rem' }} />
        <div className="fg-skeleton-line" style={{ width: '55%', height: '0.75rem' }} />
      </div>
    );
  }
  if (widget.failed) {
    return (
      <div className="fg-fo-section fg-widget-failed" role="alert">
        <WidgetHeading widget={widget} />
        <p>{t('widget_failed', 'This widget could not be loaded.')}</p>
        <button type="button" className="fg-ac-btn fg-btn-xs" onClick={onReload}>
          {t('try_again', 'Try again')}
        </button>
      </div>
    );
  }

  switch (widget.kind) {
    case 'stats_overview':
      return (
        <div className="fg-stats-grid">
          {((widget.data as StatItem[] | undefined) ?? []).map((stat, index) => (
            <StatCard key={`${stat.label}-${index}`} stat={stat} />
          ))}
        </div>
      );
    case 'chart': {
      const chart = widget.data as ChartPayload | undefined;
      return (
        <div className="fg-fo-section" style={{ height: '100%' }}>
          <WidgetHeading widget={widget} />
          {chart?.datasets?.length ? (
            <SvgChart chart={chart} title={widget.heading ?? widget.id} />
          ) : (
            <p className="fg-muted">{t('no_chart_data', 'There is no data for this chart.')}</p>
          )}
        </div>
      );
    }
    case 'table':
      return widget.data ? (
        <>
          <WidgetHeading widget={widget} />
          <TableRenderer table={widget.data as TablePayload} onPoll={onReload} />
        </>
      ) : null;
    case 'custom': {
      const Custom = widget.component ? registry.widgets[widget.component] : undefined;
      return Custom ? <Custom widget={widget} /> : null;
    }
  }
}

function StatCard({ stat }: { stat: StatItem }) {
  const router = useFilagoRouter();
  const content = (
    <>
      <div className="fg-stat-header">
        <span className="fg-stat-label">{stat.label}</span>
        {stat.icon && (
          <span className="fg-stat-icon" style={{ color: semanticColorText(stat.color ?? 'primary') }}>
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
          style={{ color: semanticColorText(stat.description_color ?? stat.color) }}
        >
          {stat.description_icon && <FilagoIcon name={stat.description_icon} size={14} />}
          <span>{stat.description}</span>
        </div>
      )}
      {stat.chart && <Sparkline data={stat.chart} color={stat.color ?? stat.description_color} />}
    </>
  );
  return stat.url ? (
    <SpaLink
      href={stat.url}
      className="fg-fo-section fg-stat-card fg-stat-link"
      onVisit={(url) => router.visit(url)}
    >
      {content}
    </SpaLink>
  ) : (
    <div className="fg-fo-section fg-stat-card">{content}</div>
  );
}

const GRID_COLUMNS = resolveColumns({ default: 12 });
const GRID_PROPS = gridProps(GRID_COLUMNS);

export function WidgetGrid({ widgets, reverbChannel, onReloadWidget }: WidgetGridProps) {
  if (widgets.length === 0) return null;
  return (
    <div {...GRID_PROPS} className={`${GRID_PROPS.className} fg-widget-grid`}>
      {widgets.map((widget) => (
        <WidgetCard
          key={widget.id}
          widget={widget}
          reverbChannel={reverbChannel}
          onReloadWidget={onReloadWidget}
        />
      ))}
    </div>
  );
}
