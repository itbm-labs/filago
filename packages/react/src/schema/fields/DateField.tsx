import React, { useEffect, useRef, useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { useLocale, useTranslate } from '../../i18n.js';
import { scrollIntoView, useOutsideClick } from '../../utils/a11y.js';
import {
  firstWeekday,
  formatDateDisplay,
  monthName,
  parseISODate,
  toISODate,
  weekdayNames,
} from '../../utils/dates.js';
import { listProp, stringProp, useField } from '../context.js';

/** A date, date and time, or time. A native input, or a calendar when the field needs one. */
export function DateField({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const { value, readOnly, set, blur } = useField(node);
  const timezone = stringProp(node, 'timezone');
  const isNative =
    node.kind === 'time_picker' ||
    (node.props?.native === true &&
      !stringProp(node, 'display_format') &&
      listProp(node, 'disabled_dates').length === 0);
  return (
    <>
      <div className="fg-input-row">
        {isNative ? <NativeInput node={node} /> : <CalendarPicker node={node} />}
        {Boolean(value) && !node.disabled && !readOnly && (
          <button
            type="button"
            className="fg-ac-btn fg-icon-btn fg-btn-xs"
            aria-label={t('clear', 'Clear')}
            onClick={() => {
              set('');
              blur();
            }}
          >
            <FilagoIcon name="heroicon-o-x-mark" size={14} />
          </button>
        )}
      </div>
      {timezone && (
        <small className="fg-fo-helper">{t('timezone', 'Time zone: :zone', { zone: timezone })}</small>
      )}
    </>
  );
}

function NativeInput({ node }: { node: SchemaNode }) {
  const { control, value, readOnly, set, blur } = useField(node);
  const hasSeconds = Boolean(node.props?.seconds);
  // The browser shows nothing for a value with a time zone or a space before the time.
  const toInputValue = (iso: string): string => {
    const parsed = parseISODate(iso);
    if (!parsed) return iso;
    if (node.kind === 'date_picker') return parsed.date;
    return `${parsed.date}T${(parsed.time || '00:00').slice(0, hasSeconds ? 8 : 5)}`;
  };
  const types: Record<string, string> = { date_picker: 'date', time_picker: 'time' };
  return (
    <input
      {...control}
      type={types[node.kind] ?? 'datetime-local'}
      className="fg-fo-input"
      readOnly={readOnly}
      min={toInputValue(stringProp(node, 'min_date') ?? '') || undefined}
      max={toInputValue(stringProp(node, 'max_date') ?? '') || undefined}
      step={hasSeconds ? 1 : undefined}
      value={toInputValue(String(value ?? ''))}
      onChange={(event) => set(event.target.value)}
      onBlur={blur}
    />
  );
}

function CalendarPicker({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const locale = useLocale();
  const { id, control, value, readOnly, set, blur } = useField(node);
  const [open, setOpen] = useState(false);
  const containerRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const text = String(value ?? '');
  const selected = parseISODate(text);
  const hasTime = node.kind === 'datetime_picker';
  const midnight = node.props?.seconds ? '00:00:00' : '00:00';
  const time = selected?.time.slice(0, midnight.length) || midnight;

  const close = () => {
    setOpen(false);
    blur();
  };
  const closeAndFocus = () => {
    close();
    triggerRef.current?.focus();
  };
  useOutsideClick(containerRef, close, open);

  const placeholder =
    node.placeholder ??
    (hasTime ? t('select_date_time', 'Select a date and time') : t('select_date', 'Select a date'));

  return (
    <div
      ref={containerRef}
      className="fg-datepicker"
      onKeyDown={(event) => {
        if (event.key !== 'Escape' || !open) return;
        event.preventDefault();
        event.stopPropagation();
        closeAndFocus();
      }}
    >
      <button
        ref={triggerRef}
        id={id}
        type="button"
        className="fg-fo-input fg-datepicker-trigger"
        disabled={node.disabled || readOnly}
        aria-expanded={open}
        aria-haspopup="dialog"
        aria-labelledby={node.label ? `${id}_label ${id}` : undefined}
        aria-describedby={control['aria-describedby']}
        aria-invalid={control['aria-invalid']}
        onClick={() => (open ? close() : setOpen(true))}
      >
        <span className={text ? undefined : 'fg-select-placeholder'}>
          {text
            ? formatDateDisplay(text, stringProp(node, 'display_format'), hasTime, locale)
            : placeholder}
        </span>
        <FilagoIcon name="heroicon-o-calendar" size={16} />
      </button>

      {open && (
        <Calendar
          node={node}
          selected={selected?.date ?? ''}
          onSelect={(date) => {
            set(hasTime ? `${date}T${time}` : date);
            if (!hasTime) closeAndFocus();
          }}
        >
          {hasTime && (
            <label className="fg-calendar-time">
              <span>{t('time', 'Time')}</span>
              <input
                type="time"
                step={node.props?.seconds ? 1 : undefined}
                className="fg-fo-input"
                // A time needs a date first.
                disabled={!selected}
                value={time}
                onChange={(event) => set(`${selected?.date}T${event.target.value || midnight}`)}
              />
            </label>
          )}
          <button type="button" className="fg-ac-btn fg-btn-xs" onClick={closeAndFocus}>
            {t('done', 'Done')}
          </button>
        </Calendar>
      )}
    </div>
  );
}

/** How many days each arrow key moves the focus. */
const KEY_DAYS: Record<string, number> = {
  ArrowLeft: -1,
  ArrowRight: 1,
  ArrowUp: -7,
  ArrowDown: 7,
};

function Calendar({
  node,
  selected,
  onSelect,
  children,
}: {
  node: SchemaNode;
  selected: string;
  onSelect: (date: string) => void;
  children: React.ReactNode;
}) {
  const t = useTranslate();
  const locale = useLocale();
  const now = new Date();
  const today = toISODate(now.getFullYear(), now.getMonth(), now.getDate());
  // The day with the focus also sets the month on the page.
  const [focused, setFocused] = useState(selected || today);
  const gridRef = useRef<HTMLDivElement>(null);
  const shouldFocusRef = useRef(true);
  useEffect(() => {
    if (!shouldFocusRef.current) return;
    shouldFocusRef.current = false;
    gridRef.current?.querySelector<HTMLElement>('[tabindex="0"]')?.focus();
  }, [focused]);

  const { year = 0, month = 0, day = 1 } = parseISODate(focused) ?? {};
  const dayCount = new Date(year, month + 1, 0).getDate();
  const blankDays = (new Date(year, month, 1).getDay() - firstWeekday(locale) + 7) % 7;
  const minDate = stringProp(node, 'min_date')?.slice(0, 10) ?? '';
  const maxDate = stringProp(node, 'max_date')?.slice(0, 10) ?? '9999';
  const disabledDates = listProp<string>(node, 'disabled_dates').map((date) => date.slice(0, 10));
  const isDisabled = (date: string) =>
    date < minDate || date > maxDate || disabledDates.includes(date);
  const showMonth = (offset: number) => {
    const lastDay = new Date(year, month + offset + 1, 0).getDate();
    setFocused(toISODate(year, month + offset, Math.min(day, lastDay)));
  };

  return (
    <div
      ref={scrollIntoView}
      className="fg-calendar-popover fg-fo-section"
      role="dialog"
      aria-label={node.label ?? t('select_date', 'Select a date')}
    >
      <div className="fg-calendar-header">
        <button
          type="button"
          className="fg-ac-btn fg-icon-btn fg-btn-xs"
          aria-label={t('previous_month', 'Previous month')}
          onClick={() => showMonth(-1)}
        >
          <FilagoIcon name="heroicon-o-chevron-left" size={14} />
        </button>
        <strong className="fg-calendar-month" aria-live="polite">
          {monthName(month, locale)} {year}
        </strong>
        <button
          type="button"
          className="fg-ac-btn fg-icon-btn fg-btn-xs"
          aria-label={t('next_month', 'Next month')}
          onClick={() => showMonth(1)}
        >
          <FilagoIcon name="heroicon-o-chevron-right" size={14} />
        </button>
      </div>

      <div
        ref={gridRef}
        className="fg-calendar-grid"
        onKeyDown={(event) => {
          const days = KEY_DAYS[event.key];
          if (!days) return;
          event.preventDefault();
          shouldFocusRef.current = true;
          setFocused(toISODate(year, month, day + days));
        }}
      >
        {weekdayNames(locale).map((name) => (
          <span key={name} className="fg-calendar-weekday" aria-hidden="true">
            {name}
          </span>
        ))}
        {Array.from({ length: dayCount }, (_, index) => {
          const date = toISODate(year, month, index + 1);
          return (
            <button
              key={date}
              type="button"
              className="fg-calendar-day"
              style={index === 0 ? { gridColumnStart: blankDays + 1 } : undefined}
              tabIndex={date === focused ? 0 : -1}
              data-selected={String(date === selected)}
              // A disabled button cannot have the focus, which the arrow keys need.
              aria-disabled={isDisabled(date)}
              aria-current={date === today ? 'date' : undefined}
              aria-label={formatDateDisplay(date, 'D MMMM YYYY', false, locale)}
              aria-pressed={date === selected}
              onClick={() => {
                if (isDisabled(date)) return;
                setFocused(date);
                onSelect(date);
              }}
            >
              {index + 1}
            </button>
          );
        })}
      </div>

      <div className="fg-calendar-footer">
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          disabled={isDisabled(today)}
          onClick={() => {
            setFocused(today);
            onSelect(today);
          }}
        >
          {t('today', 'Today')}
        </button>
        {children}
      </div>
    </div>
  );
}
