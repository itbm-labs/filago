import React from 'react';
import type { SchemaPayload, SharedProps } from '@filago/core';
import { PanelLayout } from '../shell/PanelLayout.js';
import { FormError, FormFields } from './PageParts.js';
import { LabelledInput, usePanelPage } from './support.js';
import { useSchemaForm } from './useSchemaForm.js';

export interface TenantFormPageProps {
  filago: SharedProps;
  title?: string;
  mode?: 'register' | 'profile';
  submit_url: string;
  method?: string;
  redirect_url?: string;
  schema?: SchemaPayload;
  errors?: Record<string, string[]>;
  csrf_token?: string;
}

/** Registers a tenant, or changes the settings of the current tenant. */
export function TenantFormPage({
  filago,
  title,
  mode = 'profile',
  submit_url,
  method = mode === 'register' ? 'post' : 'put',
  redirect_url,
  schema,
  errors,
  csrf_token,
}: TenantFormPageProps) {
  const page = usePanelPage(filago);
  const { t, router } = page;
  const { tenant } = filago.auth;
  const form = useSchemaForm(page, schema, {
    initialState: { name: tenant?.name ?? '', slug: tenant?.slug ?? '' },
    initialErrors: errors,
  });
  const isRegistration = mode === 'register';

  const submit = async (event: React.FormEvent) => {
    event.preventDefault();
    const body = await form.send(submit_url, method, csrf_token);
    if (!body) return;
    const destination = redirect_url || body.redirect_url;
    if (destination) router.visit(destination);
    else router.reload();
  };

  const plainInput = (name: string, label: string) => (
    <LabelledInput
      id={`fg-tenant-${name}`}
      label={label}
      name={name}
      value={String(form.state[name] ?? '')}
      onChange={(event) => form.changeField(name, event.target.value)}
      required
      errors={form.errors[name]}
    />
  );

  return (
    <PanelLayout
      filago={filago}
      title={
        title ??
        (isRegistration
          ? t('register_tenant', 'Register workspace')
          : t('tenant_profile', 'Workspace settings'))
      }
      notifications={page.notifications}
    >
      <form
        noValidate={Boolean(schema)}
        onSubmit={(event) => void submit(event)}
        className="fg-fo-section"
      >
        {schema ? (
          <FormFields form={form} />
        ) : (
          <>
            <div className="fg-field-grid">
              {plainInput('name', t('tenant_name', 'Workspace name'))}
              {plainInput('slug', t('tenant_slug', 'Slug'))}
            </div>
            {form.formError && <FormError message={form.formError} />}
          </>
        )}
        <div className="fg-form-actions">
          <button type="submit" className="fg-ac-btn" data-color="primary" disabled={form.submitting}>
            {form.submitting
              ? t('saving', 'Saving…')
              : isRegistration
                ? t('create_tenant', 'Create workspace')
                : t('save', 'Save changes')}
          </button>
        </div>
      </form>
    </PanelLayout>
  );
}
