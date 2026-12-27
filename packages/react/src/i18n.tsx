import React, { createContext, useContext, useMemo } from 'react';
import { FilagoRequestError } from '@filago/core';

/**
 * Returns the text for key in the language of the panel, or fallback. A `:name` placeholder
 * takes the value of the parameter with that name.
 */
export type Translate = (
  key: string,
  fallback: string,
  params?: Record<string, string | number>,
) => string;

/** Creates a Translate function for the texts in `PanelConfig.translations`. */
export function createTranslate(translations?: Record<string, string>): Translate {
  return (key, fallback, params = {}) =>
    (translations?.[key] || fallback).replace(/:([a-z_]+)/g, (match, name: string) =>
      name in params ? String(params[name]) : match,
    );
}

const TranslateContext = createContext<Translate>(createTranslate());
const LocaleContext = createContext('en');

/** Sets the language of the Filago components in children. PanelLayout does this for a page. */
export function TranslationsProvider({
  translations,
  locale = 'en',
  children,
}: {
  translations?: Record<string, string>;
  locale?: string;
  children?: React.ReactNode;
}) {
  const translate = useMemo(() => createTranslate(translations), [translations]);
  return (
    <LocaleContext.Provider value={locale}>
      <TranslateContext.Provider value={translate}>{children}</TranslateContext.Provider>
    </LocaleContext.Provider>
  );
}

export function useTranslate(): Translate {
  return useContext(TranslateContext);
}

/** The locale of the panel as a BCP 47 tag, for the date and number functions of the browser. */
export function useLocale(): string {
  const locale = useContext(LocaleContext).replace('_', '-');
  try {
    return Intl.getCanonicalLocales(locale)[0] ?? 'en';
  } catch {
    return 'en';
  }
}

/** Returns the text to show for a request that failed. */
export function errorText(t: Translate, error: unknown): string {
  if (error instanceof FilagoRequestError) {
    return error.fromServer
      ? error.message
      : t('request_failed', 'The request failed (HTTP :status). Try again.', { status: error.status });
  }
  // fetch rejects with a TypeError when there is no response.
  if (error instanceof Error && error.message && !(error instanceof TypeError)) return error.message;
  return t('network_error', 'Cannot connect to the server. Check your connection and try again.');
}
