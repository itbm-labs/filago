import React from 'react';
import { FilagoIcon } from './Icon.js';
import { Badge, CopyButton } from './primitives.js';
import { fontWeightValue, renderSafeMarkdown, semanticColorText } from '../utils/helpers.js';
import { sanitizeHtml } from '../utils/sanitize.js';

/** Display options that a table column and an infolist entry have in common. */
type DisplayProps = Record<string, unknown>;

function strings(value: unknown): string[] {
  return Array.isArray(value) ? value.map(String).filter(Boolean) : [];
}

/** Text as a badge, a list, Markdown, HTML, or plain text. */
export function TextValue({
  text = '',
  items,
  props = {},
  badgeColor,
  color,
  icon,
  tooltip,
}: {
  text?: string;
  items?: unknown;
  props?: DisplayProps;
  badgeColor?: string;
  color?: string;
  icon?: string;
  tooltip?: string;
}) {
  const lines = strings(items);
  if (lines.length > 0 && (props.bulleted || props.list_with_line_breaks)) {
    return (
      <ul className="fg-value-list" data-bulleted={props.bulleted ? 'true' : undefined}>
        {lines.map((line, index) => (
          <li key={index}>{line}</li>
        ))}
      </ul>
    );
  }
  if (props.markdown && text) {
    return (
      <div
        className="fg-markdown-inline"
        dangerouslySetInnerHTML={{ __html: renderSafeMarkdown(text) }}
      />
    );
  }
  if (props.html && text) return <div dangerouslySetInnerHTML={{ __html: sanitizeHtml(text) }} />;
  if (text && (badgeColor || props.badge)) {
    return (
      <Badge color={badgeColor ?? 'gray'} title={tooltip}>
        {icon && <FilagoIcon name={icon} size={13} />}
        <span>{text}</span>
      </Badge>
    );
  }
  return (
    <span
      className="fg-cell-line"
      title={tooltip}
      style={{ color: semanticColorText(color), fontWeight: fontWeightValue(props.weight) }}
    >
      {icon && <FilagoIcon name={icon} size={15} />}
      <span>{text}</span>
    </span>
  );
}

export function IconValue({
  icon,
  text = '',
  value,
  props = {},
  color,
  label,
  tooltip,
}: {
  icon?: string;
  text?: string;
  value: unknown;
  props?: DisplayProps;
  color?: string;
  label: string;
  tooltip?: string;
}) {
  const booleanIcon = value ? 'heroicon-o-check-circle' : 'heroicon-o-x-circle';
  return (
    <span title={tooltip} style={{ color: semanticColorText(color), display: 'inline-flex' }}>
      <FilagoIcon
        name={icon || (props.boolean ? booleanIcon : text)}
        size={20}
        aria-label={text || label}
      />
    </span>
  );
}

/** One or more images. remaining is the number of images that are not shown. */
export function ImageValue({
  images,
  remaining = 0,
  props = {},
  label,
  tooltip,
  defaultSize,
}: {
  images: string[];
  remaining?: number;
  props?: DisplayProps;
  label: string;
  tooltip?: string;
  defaultSize?: number;
}) {
  const fallback = typeof props.default_image_url === 'string' ? props.default_image_url : '';
  const shown = images.length > 0 ? images : fallback ? [fallback] : [];
  if (shown.length === 0) return <span className="fg-muted">—</span>;

  const circular = Boolean(props.circular);
  const stacked = Boolean(props.stacked);
  const size = typeof props.size === 'number' ? props.size : stacked ? 34 : defaultSize;
  const ring = typeof props.ring === 'number' ? props.ring : stacked ? 2 : 0;
  const hasFixedHeight = Boolean(props.square) || circular || stacked;
  const style: React.CSSProperties = {
    width: typeof props.width === 'string' ? props.width : size,
    height: typeof props.height === 'string' ? props.height : hasFixedHeight ? size : 'auto',
    maxWidth: size ? undefined : '12rem',
    objectFit: 'cover',
    borderRadius: circular ? '9999px' : '0.375rem',
    boxShadow: ring > 0 ? `0 0 0 ${ring}px var(--fg-surface)` : undefined,
  };
  return (
    <div className={stacked ? 'fg-image-stack' : 'fg-image-row'} title={tooltip}>
      {shown.map((src, index) => (
        <img key={`${src}-${index}`} src={src} alt={label} loading="lazy" style={style} />
      ))}
      {remaining > 0 && <Badge color="gray">+{remaining}</Badge>}
    </div>
  );
}

export function ColorValue({
  color = '',
  copyable,
  tooltip,
}: {
  color?: string;
  copyable?: boolean;
  tooltip?: string;
}) {
  if (!color) return <span title={tooltip}>—</span>;
  return (
    <span className="fg-cell-line" title={tooltip}>
      <span className="fg-color-swatch" style={{ backgroundColor: color }} />
      <span>{color}</span>
      {copyable && <CopyButton text={color} />}
    </span>
  );
}
