import React, { useMemo, useState } from 'react';
import type { AuthURLConfig, ColorPalette } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { TranslationsProvider, errorText, useTranslate } from '../i18n.js';
import { buildThemeVariables } from '../utils/helpers.js';
import { usePanelTheme } from '../utils/theme.js';
import { MfaSetupDetails, RecoveryCodes, readMfaSetup, readRecoveryCodes, type MfaSetup } from './mfa.js';
import {
  FieldErrors,
  LabelledInput,
  failureMessage,
  requestJson,
  type PageResponseBody,
} from './support.js';

export interface AuthPageProps {
  mode: 'login' | 'register' | 'password_reset' | 'verify_email' | 'mfa';
  brand_name: string;
  brand_logo?: string;
  dark_mode_brand_logo?: string;
  brand_logo_height?: string;
  panel_id?: string;
  submit_url?: string;
  auth_urls?: AuthURLConfig;
  csrf_token?: string;
  errors?: Record<string, string[] | string>;
  status?: string;
  mfa_enrollment_required?: boolean;
  mfa_methods?: string[];
  mfa_setup_url?: string;
  mfa_enable_url?: string;
  mfa_email_otp_url?: string;
  token?: string;
  email?: string;
  colors?: ColorPalette;
  dark_mode?: 'system' | 'light' | 'dark';
  locale?: string;
  dir?: 'ltr' | 'rtl';
  translations?: Record<string, string>;
}

export function AuthPage({ translations, locale, ...props }: AuthPageProps) {
  return (
    <TranslationsProvider translations={translations} locale={locale}>
      <AuthCard {...props} />
    </TranslationsProvider>
  );
}

type AuthCardProps = Omit<AuthPageProps, 'translations' | 'locale'>;

function errorList(value: string[] | string | undefined): string[] {
  if (!value) return [];
  return Array.isArray(value) ? value : [value];
}

function useHeading({ mode, token, mfa_enrollment_required }: AuthCardProps): string {
  const t = useTranslate();
  switch (mode) {
    case 'mfa':
      return mfa_enrollment_required
        ? t('auth.mfa_setup_title', 'Set up two-factor authentication')
        : t('auth.mfa_title', 'Two-factor verification');
    case 'register':
      return t('auth.register', 'Create an account');
    case 'password_reset':
      return token
        ? t('auth.new_password_title', 'Set new password')
        : t('auth.password_reset_title', 'Reset password');
    case 'verify_email':
      return t('auth.verify_email_title', 'Verify your email');
    default:
      return t('auth.sign_in', 'Sign in');
  }
}

function AuthCard(props: AuthCardProps) {
  const { mode, brand_name, colors, dir = 'ltr', errors = {} } = props;
  const [theme] = usePanelTheme(props.panel_id ?? '', props.dark_mode);
  const themeVars = useMemo(() => buildThemeVariables(colors), [colors]);
  const heading = useHeading(props);
  const [notice, setNotice] = useState('');
  const [requestError, setRequestError] = useState('');

  const logo = (theme === 'dark' && props.dark_mode_brand_logo) || props.brand_logo;
  const status = notice || props.status;
  const generalErrors = [
    ...errorList(errors._general),
    ...errorList(errors.error),
    ...errorList(requestError),
  ];
  const messages = { setNotice, setRequestError };

  return (
    <div className="fg-shell fg-auth-shell" dir={dir} data-fg-theme={theme} style={themeVars}>
      <main className="fg-fo-section fg-auth-card">
        <div style={{ textAlign: 'center', marginBottom: '1.5rem' }}>
          {logo ? (
            <img src={logo} alt={brand_name} style={{ height: props.brand_logo_height || '2.25rem' }} />
          ) : (
            <strong style={{ fontSize: '1.125rem' }}>{brand_name}</strong>
          )}
          <h1 style={{ fontSize: '1.25rem', margin: '0.5rem 0 0' }}>{heading}</h1>
        </div>

        {status && (
          <div className="fg-fo-section fg-callout" data-color="success" role="status">
            <FilagoIcon name="heroicon-o-check-circle" size={18} />
            <span>{status}</span>
          </div>
        )}
        {generalErrors.length > 0 && (
          <div className="fg-fo-section fg-callout" data-color="danger" role="alert">
            <FilagoIcon name="heroicon-o-exclamation-triangle" size={18} />
            <div>
              {generalErrors.map((message, index) => (
                <div key={index}>{message}</div>
              ))}
            </div>
          </div>
        )}

        {mode === 'verify_email' ? (
          <VerifyEmailForm {...props} />
        ) : mode === 'mfa' && props.mfa_enrollment_required ? (
          <MfaEnrolment {...props} {...messages} />
        ) : mode === 'mfa' ? (
          <MfaForm {...props} {...messages} />
        ) : (
          <CredentialsForm {...props} submitLabel={heading} />
        )}
        <AuthLinks {...props} />
      </main>
    </div>
  );
}

function AuthLinks({ mode, auth_urls = {}, csrf_token }: AuthCardProps) {
  const t = useTranslate();
  if (mode === 'mfa' || mode === 'verify_email') {
    // The user is signed in, so they can only leave these pages when they sign out.
    return auth_urls.logout ? (
      <form method="post" action={auth_urls.logout} className="fg-auth-links">
        {csrf_token && <input type="hidden" name="_token" value={csrf_token} />}
        <button type="submit" className="fg-link">
          {t('sign_out', 'Sign out')}
        </button>
      </form>
    ) : null;
  }
  const links: [string | undefined, string][] =
    mode === 'login'
      ? [
          [auth_urls.password_reset, t('auth.forgot_password', 'Forgot password?')],
          [auth_urls.register, t('auth.register', 'Create an account')],
        ]
      : mode === 'register'
        ? [[auth_urls.login, t('auth.have_account', 'Already have an account? Sign in')]]
        : [[auth_urls.login, t('auth.back_to_sign_in', 'Back to sign in')]];
  return (
    <div className="fg-auth-links">
      {links.map(
        ([url, label]) =>
          url && (
            <a key={label} href={url} className="fg-link">
              {label}
            </a>
          ),
      )}
    </div>
  );
}

/** A form that the browser sends, so that it works with password managers and redirects. */
function BrowserForm({
  action,
  csrfToken,
  submitLabel,
  children,
}: {
  action?: string;
  csrfToken?: string;
  submitLabel: string;
  children?: React.ReactNode;
}) {
  return (
    <form method="post" action={action} className="fg-stack">
      {csrfToken && <input type="hidden" name="_token" value={csrfToken} />}
      {children}
      <button type="submit" className="fg-ac-btn fg-btn-block" data-color="primary">
        {submitLabel}
      </button>
    </form>
  );
}

function VerifyEmailForm({ submit_url, csrf_token }: AuthCardProps) {
  const t = useTranslate();
  return (
    <div className="fg-stack">
      <p className="fg-auth-text">
        {t(
          'auth.verify_email_text',
          'We sent a verification link to your email address. Open the link to continue.',
        )}
      </p>
      <BrowserForm
        action={submit_url}
        csrfToken={csrf_token}
        submitLabel={t('auth.resend_verification', 'Resend verification email')}
      />
    </div>
  );
}

function CredentialsForm({
  mode,
  submit_url,
  csrf_token,
  token,
  email: initialEmail = '',
  errors = {},
  submitLabel,
}: AuthCardProps & { submitLabel: string }) {
  const t = useTranslate();
  const [showPassword, setShowPassword] = useState(false);
  const [email, setEmail] = useState(initialEmail);
  const setsPassword = mode === 'register' || Boolean(token);
  const passwordType = showPassword ? 'text' : 'password';

  return (
    <BrowserForm action={submit_url} csrfToken={csrf_token} submitLabel={submitLabel}>
      {token && <input type="hidden" name="token" value={token} />}
      {mode === 'register' && (
        <LabelledInput
          id="fg-name"
          label={t('name', 'Name')}
          name="name"
          autoComplete="name"
          required
          errors={errorList(errors.name)}
        />
      )}
      <LabelledInput
        id="fg-email"
        label={t('email', 'Email')}
        name="email"
        type="email"
        autoComplete="email"
        value={email}
        onChange={(event) => setEmail(event.target.value)}
        required
        errors={errorList(errors.email)}
      />
      {(mode === 'login' || setsPassword) && (
        <div className="fg-fo-field">
          <label htmlFor="fg-password" className="fg-fo-label">
            {t('password', 'Password')}
          </label>
          <div className="fg-input-group">
            <input
              id="fg-password"
              name="password"
              type={passwordType}
              autoComplete={setsPassword ? 'new-password' : 'current-password'}
              className="fg-input-bare"
              required
            />
            <button
              type="button"
              className="fg-input-affix fg-input-affix-btn"
              aria-label={
                showPassword
                  ? t('hide_password', 'Hide password')
                  : t('show_password', 'Show password')
              }
              onClick={() => setShowPassword((shown) => !shown)}
            >
              <FilagoIcon
                name={showPassword ? 'heroicon-o-eye-slash' : 'heroicon-o-eye'}
                size={16}
              />
            </button>
          </div>
          <FieldErrors errors={errorList(errors.password)} />
        </div>
      )}
      {setsPassword && (
        <LabelledInput
          id="fg-password-confirm"
          label={t('confirm_password', 'Confirm password')}
          name="password_confirmation"
          type={passwordType}
          autoComplete="new-password"
          required
          errors={errorList(errors.password_confirmation)}
        />
      )}
      {mode === 'login' && (
        <label className="fg-checkbox-item" style={{ fontSize: '0.875rem' }}>
          <input type="checkbox" name="remember" value="1" />
          <span>{t('auth.remember_me', 'Remember me')}</span>
        </label>
      )}
    </BrowserForm>
  );
}

interface MessageSetters {
  setNotice: (message: string) => void;
  setRequestError: (message: string) => void;
}

/** Sends the MFA requests of the page, and shows their errors in the card. */
function useMfaRequest(csrfToken: string | undefined, { setNotice, setRequestError }: MessageSetters) {
  const t = useTranslate();
  const [busy, setBusy] = useState(false);
  const send = async (url: string, payload = {}): Promise<PageResponseBody | null> => {
    setBusy(true);
    setNotice('');
    setRequestError('');
    try {
      const { res, body } = await requestJson(url, 'post', payload, csrfToken);
      if (res.ok) return body;
      setRequestError(failureMessage(t, res, body));
    } catch (err) {
      setRequestError(errorText(t, err));
    } finally {
      setBusy(false);
    }
    return null;
  };
  return { busy, send };
}

type MfaMethod = 'totp' | 'email_otp' | 'recovery_code';

function MfaForm({
  submit_url,
  csrf_token,
  mfa_methods = [],
  mfa_email_otp_url,
  errors = {},
  ...messages
}: AuthCardProps & MessageSetters) {
  const t = useTranslate();
  const { busy, send } = useMfaRequest(csrf_token, messages);
  const [method, setMethod] = useState<MfaMethod>('totp');
  const usesRecoveryCode = method === 'recovery_code';
  const inputName = usesRecoveryCode ? 'recovery_code' : 'code';
  const label = {
    totp: t('auth.code', 'Verification code'),
    email_otp: t('auth.email_code', 'Email verification code'),
    recovery_code: t('auth.recovery_code', 'Recovery code'),
  }[method];

  const sendEmailCode = async () => {
    if (!mfa_email_otp_url || !(await send(mfa_email_otp_url))) return;
    setMethod('email_otp');
    messages.setNotice(t('auth.email_code_sent', 'We sent a verification code to your email.'));
  };

  return (
    <BrowserForm action={submit_url} csrfToken={csrf_token} submitLabel={t('auth.verify', 'Verify')}>
      {!usesRecoveryCode && <input type="hidden" name="method" value={method} />}
      <LabelledInput
        key={inputName}
        id="fg-mfa-code"
        label={label}
        name={inputName}
        inputMode={usesRecoveryCode ? 'text' : 'numeric'}
        autoComplete={usesRecoveryCode ? 'off' : 'one-time-code'}
        placeholder={usesRecoveryCode ? 'XXXX-XXXX-XXXX-XXXX-XXXX' : '000000'}
        required
        errors={errorList(errors[inputName])}
      />
      <div style={{ display: 'flex', gap: '0.5rem', flexWrap: 'wrap' }}>
        <button
          type="button"
          className="fg-ac-btn fg-btn-xs"
          onClick={() => setMethod(usesRecoveryCode ? 'totp' : 'recovery_code')}
        >
          {usesRecoveryCode
            ? t('auth.use_code', 'Use an authenticator code')
            : t('auth.use_recovery_code', 'Use a recovery code')}
        </button>
        {mfa_email_otp_url && mfa_methods.includes('email_otp') && (
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            disabled={busy}
            onClick={() => void sendEmailCode()}
          >
            {t('auth.send_email_code', 'Send code by email')}
          </button>
        )}
      </div>
    </BrowserForm>
  );
}

function MfaEnrolment({
  csrf_token,
  mfa_setup_url,
  mfa_enable_url,
  ...messages
}: AuthCardProps & MessageSetters) {
  const t = useTranslate();
  const { busy, send } = useMfaRequest(csrf_token, messages);
  const [setup, setSetup] = useState<MfaSetup | null>(null);
  const [code, setCode] = useState('');
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [continueUrl, setContinueUrl] = useState('');

  const start = async () => {
    const body = mfa_setup_url && (await send(mfa_setup_url));
    if (body) setSetup(readMfaSetup(body));
  };

  const confirm = async (event: React.FormEvent) => {
    event.preventDefault();
    const body = mfa_enable_url && (await send(mfa_enable_url, { code }));
    if (!body) return;
    const codes = readRecoveryCodes(body);
    if (codes.length === 0) {
      if (body.redirect_url) window.location.assign(body.redirect_url);
      return;
    }
    setRecoveryCodes(codes);
    setContinueUrl(body.redirect_url ?? '');
    messages.setNotice(
      t('auth.mfa_enabled', 'Two-factor authentication is on. Save your recovery codes.'),
    );
  };

  if (recoveryCodes.length > 0) {
    return (
      <div className="fg-stack">
        <RecoveryCodes codes={recoveryCodes} />
        {continueUrl && (
          <a href={continueUrl} className="fg-ac-btn fg-btn-block" data-color="primary">
            {t('auth.continue', 'Continue')}
          </a>
        )}
      </div>
    );
  }
  if (!setup) {
    return (
      <div className="fg-stack">
        <p className="fg-auth-text">
          {t('auth.mfa_required', 'You must set up two-factor authentication before you can continue.')}
        </p>
        <button
          type="button"
          className="fg-ac-btn fg-btn-block"
          data-color="primary"
          disabled={busy || !mfa_setup_url}
          onClick={() => void start()}
        >
          <FilagoIcon name="heroicon-o-key" size={16} />
          <span>{t('mfa.set_up', 'Set up authenticator app')}</span>
        </button>
      </div>
    );
  }
  return (
    <form onSubmit={(event) => void confirm(event)} className="fg-stack">
      <MfaSetupDetails setup={setup} />
      <LabelledInput
        id="fg-mfa-enrol-code"
        label={t('auth.code', 'Verification code')}
        inputMode="numeric"
        autoComplete="one-time-code"
        placeholder="000000"
        value={code}
        onChange={(event) => setCode(event.target.value)}
        required
      />
      <button
        type="submit"
        className="fg-ac-btn fg-btn-block"
        data-color="primary"
        disabled={busy || !code.trim()}
      >
        {t('mfa.confirm', 'Confirm and turn on')}
      </button>
    </form>
  );
}
