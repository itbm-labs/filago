import React, { useState } from 'react';
import type { SharedProps } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { Badge } from '../components/primitives.js';
import { errorText } from '../i18n.js';
import { PanelLayout } from '../shell/PanelLayout.js';
import { MfaSetupDetails, RecoveryCodes, readMfaSetup, readRecoveryCodes, type MfaSetup } from './mfa.js';
import {
  LabelledInput,
  failureMessage,
  makeToast,
  requestJson,
  usePanelPage,
  type PageResponseBody,
  type PanelPage,
} from './support.js';

export interface ProfilePageProps {
  filago: SharedProps;
  title?: string;
  user?: { name?: string; email?: string };
  profile_url?: string;
  password_url?: string;
  /** True when users can set up two-factor authentication. */
  mfa_enabled?: boolean;
  mfa_url?: string;
  mfa_status?: { enabled: boolean };
  csrf_token?: string;
  errors?: Record<string, string[]>;
  status?: string;
}

export function ProfilePage({
  filago,
  title,
  user,
  profile_url,
  password_url,
  mfa_enabled = false,
  mfa_url,
  mfa_status,
  csrf_token,
  errors,
  status,
}: ProfilePageProps) {
  const page = usePanelPage(filago, status ? [makeToast(status)] : []);
  const { t, endpoints } = page;

  return (
    <PanelLayout
      filago={filago}
      title={title ?? t('profile', 'Profile')}
      notifications={page.notifications}
    >
      <div className="fg-stack" style={{ gap: '1.5rem' }}>
        <ProfileForm
          page={page}
          url={profile_url || endpoints.profile}
          csrfToken={csrf_token}
          initialErrors={errors}
          initialValues={{
            name: user?.name ?? filago.auth.user?.name ?? '',
            email: user?.email ?? '',
          }}
        />
        <PasswordForm
          page={page}
          url={password_url || `${endpoints.profile}/password`}
          csrfToken={csrf_token}
        />
        {mfa_enabled && (
          <MfaSection
            page={page}
            url={mfa_url || `${endpoints.profile}/mfa`}
            csrfToken={csrf_token}
            initiallyActive={mfa_status?.enabled ?? false}
          />
        )}
      </div>
    </PanelLayout>
  );
}

interface SectionProps {
  page: PanelPage;
  url: string;
  csrfToken?: string;
}

/** Sends one section of the page. A failure without field errors shows as a toast. */
function useSectionRequest({ page: { t, notify }, url, csrfToken }: SectionProps) {
  const [errors, setErrors] = useState<Record<string, string[]>>({});
  const [busy, setBusy] = useState(false);
  const send = async (
    method: string,
    payload: unknown,
    path = '',
  ): Promise<PageResponseBody | null> => {
    setBusy(true);
    setErrors({});
    try {
      const { res, body } = await requestJson(url + path, method, payload, csrfToken);
      if (res.ok) return body;
      if (body.errors) setErrors(body.errors);
      else notify(makeToast(failureMessage(t, res, body), 'danger'));
    } catch (err) {
      notify(makeToast(errorText(t, err), 'danger'));
    } finally {
      setBusy(false);
    }
    return null;
  };
  return { errors, setErrors, busy, send };
}

function Section({
  title,
  aside,
  children,
}: {
  title: string;
  aside?: React.ReactNode;
  children: React.ReactNode;
}) {
  return (
    <section className="fg-fo-section" aria-label={title}>
      <div className="fg-section-heading">
        <h2 className="fg-section-title">{title}</h2>
        {aside}
      </div>
      {children}
    </section>
  );
}

function SubmitRow({ busy, label }: { busy: boolean; label: string }) {
  return (
    <div className="fg-form-actions">
      <button type="submit" className="fg-ac-btn" data-color="primary" disabled={busy}>
        {label}
      </button>
    </div>
  );
}

function ProfileForm({
  initialValues,
  initialErrors = {},
  ...section
}: SectionProps & {
  initialValues: { name: string; email: string };
  initialErrors?: Record<string, string[]>;
}) {
  const { t, router } = section.page;
  const { errors: sentErrors, busy, send } = useSectionRequest(section);
  const [values, setValues] = useState(initialValues);
  const [submitted, setSubmitted] = useState(false);
  const errors = submitted ? sentErrors : initialErrors;

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    setSubmitted(true);
    // The reload shows the new name in the menu, and the message of the server.
    if (await send('put', values)) router.reload();
  };

  return (
    <Section title={t('profile_information', 'Profile information')}>
      <form onSubmit={(event) => void submit(event)}>
        <div className="fg-field-grid">
          <LabelledInput
            id="fg-profile-name"
            label={t('name', 'Name')}
            name="name"
            autoComplete="name"
            value={values.name}
            onChange={(event) => setValues({ ...values, name: event.target.value })}
            required
            errors={errors.name}
          />
          <LabelledInput
            id="fg-profile-email"
            label={t('email', 'Email')}
            name="email"
            type="email"
            autoComplete="email"
            value={values.email}
            onChange={(event) => setValues({ ...values, email: event.target.value })}
            required
            errors={errors.email}
          />
        </div>
        <SubmitRow busy={busy} label={busy ? t('saving', 'Saving…') : t('save', 'Save changes')} />
      </form>
    </Section>
  );
}

const EMPTY_PASSWORDS = { current_password: '', password: '', password_confirmation: '' };

function PasswordForm(section: SectionProps) {
  const { t, router } = section.page;
  const { errors, busy, send } = useSectionRequest(section);
  const [values, setValues] = useState(EMPTY_PASSWORDS);

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    if (!(await send('put', values))) return;
    setValues(EMPTY_PASSWORDS);
    router.reload();
  };

  const input = (name: keyof typeof EMPTY_PASSWORDS, label: string) => (
    <LabelledInput
      id={`fg-${name.replaceAll('_', '-')}`}
      label={label}
      type="password"
      name={name}
      autoComplete={name === 'current_password' ? 'current-password' : 'new-password'}
      value={values[name]}
      onChange={(event) => setValues({ ...values, [name]: event.target.value })}
      required
      errors={errors[name]}
    />
  );

  return (
    <Section title={t('update_password', 'Update password')}>
      <form onSubmit={(event) => void submit(event)}>
        <div className="fg-field-grid">
          {input('current_password', t('current_password', 'Current password'))}
          {input('password', t('new_password', 'New password'))}
          {input('password_confirmation', t('confirm_password', 'Confirm password'))}
        </div>
        <SubmitRow
          busy={busy}
          label={busy ? t('saving', 'Saving…') : t('update_password', 'Update password')}
        />
      </form>
    </Section>
  );
}

function MfaSection({ initiallyActive, ...section }: SectionProps & { initiallyActive: boolean }) {
  const { t, notify } = section.page;
  const { errors, busy, send } = useSectionRequest(section);
  const [active, setActive] = useState(initiallyActive);
  const [setup, setSetup] = useState<MfaSetup | null>(null);
  const [codes, setCodes] = useState<string[]>([]);
  const [code, setCode] = useState('');
  const [password, setPassword] = useState('');

  const start = async () => {
    const body = await send('post', {}, '/setup');
    if (body) setSetup(readMfaSetup(body));
  };
  const confirm = async (event: React.FormEvent) => {
    event.preventDefault();
    const body = await send('post', { code }, '/enable');
    if (!body) return;
    setActive(true);
    setSetup(null);
    setCode('');
    setCodes(readRecoveryCodes(body));
    notify(makeToast(t('mfa.turned_on', 'Two-factor authentication is on.')));
  };
  const regenerate = async () => {
    const body = await send('post', { password }, '/recovery-codes');
    if (!body) return;
    setPassword('');
    setCodes(readRecoveryCodes(body));
    notify(makeToast(t('mfa.codes_regenerated', 'You have new recovery codes. The old codes no longer work.')));
  };
  const disable = async () => {
    if (!(await send('delete', { password }))) return;
    setActive(false);
    setPassword('');
    setCodes([]);
    notify(makeToast(t('mfa.turned_off', 'Two-factor authentication is off.'), 'info'));
  };

  return (
    <Section
      title={t('mfa.title', 'Two-factor authentication')}
      aside={
        <Badge color={active ? 'success' : 'gray'}>
          {active ? t('mfa.on', 'On') : t('mfa.off', 'Off')}
        </Badge>
      }
    >
      <div className="fg-stack">
        {!active && !setup && (
          <div>
            <button
              type="button"
              className="fg-ac-btn"
              data-color="primary"
              disabled={busy}
              onClick={() => void start()}
            >
              <FilagoIcon name="heroicon-o-key" size={15} />
              <span>{t('mfa.set_up', 'Set up authenticator app')}</span>
            </button>
          </div>
        )}

        {!active && setup && (
          <form onSubmit={(event) => void confirm(event)} className="fg-stack">
            <MfaSetupDetails setup={setup} />
            <div className="fg-inline-form">
              <LabelledInput
                id="fg-totp-confirm"
                label={t('auth.code', 'Verification code')}
                inputMode="numeric"
                autoComplete="one-time-code"
                placeholder="000000"
                value={code}
                onChange={(event) => setCode(event.target.value)}
                errors={errors.code}
              />
              <button
                type="submit"
                className="fg-ac-btn"
                data-color="primary"
                disabled={busy || !code.trim()}
              >
                {t('mfa.confirm', 'Confirm and turn on')}
              </button>
            </div>
          </form>
        )}

        {codes.length > 0 && <RecoveryCodes codes={codes} />}

        {active && (
          <div className="fg-inline-form">
            <LabelledInput
              id="fg-mfa-password"
              label={t('current_password', 'Current password')}
              type="password"
              autoComplete="current-password"
              value={password}
              onChange={(event) => setPassword(event.target.value)}
              errors={errors.password}
            />
            <button
              type="button"
              className="fg-ac-btn"
              disabled={busy || !password}
              onClick={() => void regenerate()}
            >
              {t('mfa.regenerate', 'Get new recovery codes')}
            </button>
            <button
              type="button"
              className="fg-ac-btn"
              data-color="danger"
              disabled={busy || !password}
              onClick={() => void disable()}
            >
              {t('mfa.turn_off', 'Turn off')}
            </button>
          </div>
        )}
      </div>
    </Section>
  );
}
