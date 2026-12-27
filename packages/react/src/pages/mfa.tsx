import React from 'react';
import { FilagoIcon } from '../components/Icon.js';
import { useTranslate } from '../i18n.js';
import { copyTextToClipboard } from '../utils/helpers.js';
import type { PageResponseBody } from './support.js';

/** What the user needs to add the account to an authenticator app. */
export interface MfaSetup {
  secret: string;
  qrSvg: string;
}

export function readMfaSetup(body: PageResponseBody): MfaSetup {
  const text = (value: unknown) => (typeof value === 'string' ? value : '');
  return { secret: text(body.secret), qrSvg: text(body.qr_svg) };
}

export function readRecoveryCodes(body: PageResponseBody): string[] {
  return Array.isArray(body.recovery_codes) ? body.recovery_codes.map(String) : [];
}

export function MfaSetupDetails({ setup }: { setup: MfaSetup }) {
  const t = useTranslate();
  return (
    <>
      <p className="fg-auth-text">
        {t(
          'mfa.scan',
          'Scan the QR code with your authenticator app, or enter the setup key. Then enter the 6-digit code from the app.',
        )}
      </p>
      {setup.qrSvg && (
        <div className="fg-qr-wrap">
          <img
            src={`data:image/svg+xml;utf8,${encodeURIComponent(setup.qrSvg)}`}
            alt={t('mfa.qr_code', 'QR code for the authenticator app')}
            className="fg-qr-code"
          />
        </div>
      )}
      <div className="fg-fo-section" style={{ background: 'var(--fg-surface-muted)' }}>
        <div style={{ fontSize: '0.75rem', opacity: 0.75 }}>{t('mfa.setup_key', 'Setup key')}</div>
        <code style={{ fontSize: '0.9rem', fontWeight: 600, wordBreak: 'break-all' }}>
          {setup.secret}
        </code>
      </div>
    </>
  );
}

export function RecoveryCodes({ codes }: { codes: string[] }) {
  const t = useTranslate();
  return (
    <>
      <p className="fg-auth-text">
        {t(
          'mfa.recovery_text',
          'Keep these recovery codes in a safe place. You can use each code one time if you lose your authenticator app. They are not shown again.',
        )}
      </p>
      <div className="fg-recovery-codes">
        {codes.map((code) => (
          <code key={code} className="fg-recovery-code">
            {code}
          </code>
        ))}
      </div>
      <button
        type="button"
        className="fg-ac-btn"
        onClick={() => void copyTextToClipboard(codes.join('\n'))}
      >
        <FilagoIcon name="heroicon-o-clipboard" size={15} />
        <span>{t('mfa.copy_codes', 'Copy recovery codes')}</span>
      </button>
    </>
  );
}
