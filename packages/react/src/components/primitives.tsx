import React, { useEffect, useState } from 'react';
import { isSafeLink, type Notification } from '@filago/core';
import { FilagoIcon } from './Icon.js';
import { useTranslate } from '../i18n.js';
import { copyTextToClipboard } from '../utils/helpers.js';

export function Badge({
  color = 'primary',
  title,
  children,
}: {
  color?: string;
  title?: string;
  children: React.ReactNode;
}) {
  return (
    <span className="fg-ta-badge" data-color={color} title={title}>
      {children}
    </span>
  );
}

/** True for a click that must navigate in the page, not in a new tab or window. */
export function isPlainLeftClick(event: React.MouseEvent): boolean {
  return (
    event.button === 0 && !event.metaKey && !event.ctrlKey && !event.shiftKey && !event.altKey
  );
}

/**
 * A link that calls onVisit for a plain click. Other clicks keep the browser behaviour,
 * for example Ctrl+click to open a new tab. An unsafe URL, such as a `javascript:` URL,
 * gives plain text.
 */
export function SpaLink({
  href,
  onVisit,
  ...rest
}: Omit<React.AnchorHTMLAttributes<HTMLAnchorElement>, 'onClick' | 'href'> & {
  href: string;
  onVisit: (url: string) => void;
}) {
  if (!isSafeLink(href)) return <span {...rest} />;
  return (
    <a
      {...rest}
      href={href}
      onClick={(event) => {
        if (!isPlainLeftClick(event)) return;
        event.preventDefault();
        onVisit(href);
      }}
    />
  );
}

export function CopyButton({ text }: { text: string }) {
  const t = useTranslate();
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => setCopied(false), 1500);
    return () => clearTimeout(timer);
  }, [copied]);
  const label = copied ? t('copied', 'Copied') : t('copy', 'Copy');
  return (
    <button
      type="button"
      className="fg-ac-btn fg-icon-btn fg-btn-xs"
      aria-label={label}
      title={label}
      onClick={() => void copyTextToClipboard(text).then(setCopied)}
    >
      <FilagoIcon
        name={copied ? 'heroicon-o-clipboard-document-check' : 'heroicon-o-clipboard'}
        size={14}
      />
    </button>
  );
}

export function notificationIcon(notification: Pick<Notification, 'icon' | 'status'>): string {
  if (notification.icon) return notification.icon;
  switch (notification.status) {
    case 'success':
      return 'heroicon-o-check-circle';
    case 'warning':
      return 'heroicon-o-exclamation-triangle';
    case 'danger':
      return 'heroicon-o-x-circle';
    default:
      return 'heroicon-o-information-circle';
  }
}
