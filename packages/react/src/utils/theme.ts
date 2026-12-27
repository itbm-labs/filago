import { useEffect, useState } from 'react';
import { useStoredState } from './hooks.js';

export type Theme = 'light' | 'dark';

/**
 * Returns the theme of a panel and a function that changes it. The browser keeps the choice
 * of the user. Without a choice, the theme is the setting of the panel or, for 'system', of
 * the operating system.
 */
export function usePanelTheme(panelId: string, setting: string | undefined): [Theme, () => void] {
  const [chosen, setChosen] = useStoredState<Theme | null>(`fg_theme_${panelId}`, null);
  const [systemIsDark, setSystemIsDark] = useState(false);

  useEffect(() => {
    if (setting !== 'system' || typeof window.matchMedia !== 'function') return;
    const query = window.matchMedia('(prefers-color-scheme: dark)');
    setSystemIsDark(query.matches);
    const onChange = (event: MediaQueryListEvent) => setSystemIsDark(event.matches);
    query.addEventListener('change', onChange);
    return () => query.removeEventListener('change', onChange);
  }, [setting]);

  const theme: Theme =
    chosen ?? (setting === 'dark' || (setting === 'system' && systemIsDark) ? 'dark' : 'light');

  // Tailwind utilities of the application use the class on the document.
  useEffect(() => {
    document.documentElement.classList.toggle('dark', theme === 'dark');
  }, [theme]);

  return [theme, () => setChosen(theme === 'dark' ? 'light' : 'dark')];
}
