import React, { useState } from 'react';
import type { SchemaNode } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { errorText, useTranslate } from '../i18n.js';
import { resolveColumns } from '../utils/grid.js';
import { numberProp, SchemaContext, stringProp, useRevealErrors, useSchema } from './context.js';
import type { InlineActionDescriptor } from './InlineActions.js';
import { NodeGrid } from './NodeView.js';

/** Form steps. The server validates a step before the user can go to a later one. */
export function Wizard({ node }: { node: SchemaNode }) {
  const t = useTranslate();
  const schema = useSchema();
  const { onValidateWizardStep, onTriggerAction, state } = schema;
  const allSteps = node.children ?? [];
  const steps = allSteps.filter((step) => step.visible);
  const [activeId, setActiveId] = useState(
    () => allSteps[Math.min(numberProp(node, 'start_on_step') ?? 0, allSteps.length - 1)]?.id,
  );
  const [validating, setValidating] = useState(false);
  const [stepErrors, setStepErrors] = useState<Record<string, string[]>>({});
  const [failure, setFailure] = useState('');

  // The active step can become hidden.
  const active = Math.max(0, steps.findIndex((step) => step.id === activeId));
  const current = steps[active];
  const openStep = (index: number) => {
    setStepErrors({});
    setFailure('');
    setActiveId(steps[index].id);
  };
  useRevealErrors(steps, active, openStep);
  if (!current) return null;

  const isSkippable = Boolean(node.props?.skippable);
  const goTo = async (index: number) => {
    if (index <= active || !onValidateWizardStep) {
      openStep(index);
      return;
    }
    setValidating(true);
    setFailure('');
    try {
      // The server counts every step, including the hidden ones.
      const result = await onValidateWizardStep(node.id, allSteps.indexOf(current), state);
      if (result.valid) openStep(index);
      else setStepErrors(result.errors ?? {});
    } catch (err) {
      setFailure(errorText(t, err));
    } finally {
      setValidating(false);
    }
  };

  const submitAction = node.props?.submit_action as InlineActionDescriptor | undefined;
  return (
    <div className="fg-fo-section fg-wizard">
      <ol className="fg-wizard-steps">
        {steps.map((step, index) => {
          const isDone = index < active;
          const icon = isDone ? 'heroicon-o-check' : stringProp(step, 'icon');
          return (
            <li
              key={step.id}
              className="fg-wizard-step-item"
              data-state={index === active ? 'current' : isDone ? 'complete' : 'upcoming'}
            >
              <button
                type="button"
                className="fg-wizard-step-btn"
                aria-current={index === active ? 'step' : undefined}
                disabled={validating || (index > active && !isSkippable)}
                onClick={() => void goTo(index)}
              >
                <span className="fg-wizard-step-index">
                  {icon ? <FilagoIcon name={icon} size={14} /> : index + 1}
                </span>
                <span>{step.label}</span>
              </button>
            </li>
          );
        })}
      </ol>

      <SchemaContext.Provider
        value={{
          ...schema,
          errors: { ...schema.errors, ...stepErrors },
          change: (changed, path, value) => {
            setStepErrors(({ [path]: _fixed, ...rest }) => rest);
            schema.change(changed, path, value);
          },
        }}
      >
        <NodeGrid
          key={current.id}
          nodes={current.children}
          columns={resolveColumns(current.columns ?? node.columns)}
        />
      </SchemaContext.Provider>
      {failure && (
        <p role="alert" className="fg-fo-error">
          {failure}
        </p>
      )}

      <div className="fg-wizard-footer">
        <button
          type="button"
          className="fg-ac-btn"
          disabled={active === 0 || validating}
          onClick={() => openStep(active - 1)}
        >
          {t('previous', 'Previous')}
        </button>
        {active < steps.length - 1 ? (
          <button
            type="button"
            className="fg-ac-btn"
            data-color="primary"
            disabled={validating}
            onClick={() => void goTo(active + 1)}
          >
            {validating ? t('validating', 'Checking…') : t('next', 'Next')}
          </button>
        ) : (
          submitAction && (
            <button
              type="button"
              className="fg-ac-btn"
              data-color={submitAction.color ?? 'primary'}
              onClick={() => onTriggerAction?.({ action: submitAction.name })}
            >
              {submitAction.icon && <FilagoIcon name={submitAction.icon} size={15} />}
              <span>{submitAction.label ?? submitAction.name}</span>
            </button>
          )
        )}
      </div>
    </div>
  );
}
