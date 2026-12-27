import React, { useState } from 'react';
import type { SelectOption } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';
import { useTranslate, type Translate } from '../i18n.js';

export interface QueryBuilderRuleConfig {
  column: string;
  label: string;
  kind?: 'text' | 'number' | 'boolean' | 'date' | 'select' | string;
  operators: string[];
  options?: SelectOption[];
}

export interface QueryBuilderRuleNode {
  key: string;
  operator: string;
  value?: unknown;
}

export interface QueryBuilderGroupNode {
  combiner: 'and' | 'or';
  children: QueryBuilderNode[];
}

export type QueryBuilderNode = QueryBuilderRuleNode | QueryBuilderGroupNode;

export interface QueryBuilderInputProps {
  rules: QueryBuilderRuleConfig[];
  value: unknown;
  onChange: (next: QueryBuilderGroupNode) => void;
  disabled?: boolean;
  label?: string;
}

function operatorLabel(t: Translate, operator: string): string {
  const labels: Record<string, string> = {
    eq: t('operator_eq', 'equals'),
    neq: t('operator_neq', 'does not equal'),
    contains: t('operator_contains', 'contains'),
    not_contains: t('operator_not_contains', 'does not contain'),
    starts_with: t('operator_starts_with', 'starts with'),
    ends_with: t('operator_ends_with', 'ends with'),
    gt: t('operator_gt', 'is greater than'),
    gte: t('operator_gte', 'is greater than or equal to'),
    lt: t('operator_lt', 'is less than'),
    lte: t('operator_lte', 'is less than or equal to'),
    between: t('operator_between', 'is between'),
    in: t('operator_in', 'is any of'),
    not_in: t('operator_not_in', 'is none of'),
    is_true: t('operator_is_true', 'is true'),
    is_false: t('operator_is_false', 'is false'),
    date_eq: t('operator_date_eq', 'is on'),
    date_gt: t('operator_date_gt', 'is after'),
    date_lt: t('operator_date_lt', 'is before'),
    null: t('operator_null', 'is empty'),
    not_null: t('operator_not_null', 'is not empty'),
  };
  return labels[operator] ?? operator;
}

const VALUELESS_OPERATORS = new Set(['null', 'not_null', 'is_true', 'is_false']);

function isGroupNode(node: QueryBuilderNode): node is QueryBuilderGroupNode {
  return 'children' in node && Array.isArray(node.children);
}

function defaultValueFor(rule: QueryBuilderRuleConfig | undefined, operator: string): unknown {
  if (VALUELESS_OPERATORS.has(operator)) {
    if (operator === 'is_true') return true;
    if (operator === 'is_false') return false;
    return null;
  }
  if (operator === 'between') return ['', ''];
  if (operator === 'in' || operator === 'not_in') return [];
  if (rule?.kind === 'boolean') return true;
  if (rule?.kind === 'select' && rule.options && rule.options.length > 0) {
    return rule.options[0].value;
  }
  return '';
}

function createDefaultRule(rules: QueryBuilderRuleConfig[]): QueryBuilderRuleNode {
  const first = rules[0];
  if (!first) {
    return { key: '', operator: 'eq', value: '' };
  }
  const op = first.operators[0] ?? 'eq';
  return {
    key: first.column,
    operator: op,
    value: defaultValueFor(first, op),
  };
}

function normalizeRootGroup(raw: unknown): QueryBuilderGroupNode {
  if (raw && typeof raw === 'object' && !Array.isArray(raw)) {
    const rec = raw as Record<string, unknown>;
    if (Array.isArray(rec.children)) {
      const combiner = String(rec.combiner ?? 'and').toLowerCase() === 'or' ? 'or' : 'and';
      const children: QueryBuilderNode[] = [];
      for (const child of rec.children) {
        if (!child || typeof child !== 'object') continue;
        const c = child as Record<string, unknown>;
        if (Array.isArray(c.children)) {
          children.push(normalizeRootGroup(c));
        } else if (typeof c.key === 'string') {
          children.push({
            key: c.key,
            operator: typeof c.operator === 'string' ? c.operator : 'eq',
            value: c.value,
          });
        }
      }
      return { combiner, children };
    }
    if (typeof rec.key === 'string') {
      return {
        combiner: 'and',
        children: [
          {
            key: rec.key,
            operator: typeof rec.operator === 'string' ? rec.operator : 'eq',
            value: rec.value,
          },
        ],
      };
    }
  }
  return { combiner: 'and', children: [] };
}

export function QueryBuilderInput({
  rules,
  value,
  onChange,
  disabled = false,
  label,
}: QueryBuilderInputProps) {
  const t = useTranslate();
  const root = normalizeRootGroup(value);

  return (
    <div className="fg-qb" role="group" aria-label={label ?? t('query_builder', 'Query builder')}>
      <QueryBuilderGroupEditor
        group={root}
        rules={rules}
        disabled={disabled}
        depth={0}
        onChange={onChange}
      />
    </div>
  );
}

interface GroupEditorProps {
  group: QueryBuilderGroupNode;
  rules: QueryBuilderRuleConfig[];
  disabled: boolean;
  depth: number;
  onChange: (next: QueryBuilderGroupNode) => void;
  onRemove?: () => void;
}

function QueryBuilderGroupEditor({
  group,
  rules,
  disabled,
  depth,
  onChange,
  onRemove,
}: GroupEditorProps) {
  const t = useTranslate();
  const ruleMap = new Map(rules.map((r) => [r.column, r]));

  const updateChild = (index: number, nextChild: QueryBuilderNode) => {
    const children = group.children.map((c, i) => (i === index ? nextChild : c));
    onChange({ ...group, children });
  };

  const removeChild = (index: number) => {
    const children = group.children.filter((_, i) => i !== index);
    onChange({ ...group, children });
  };

  const addRule = () => {
    onChange({
      ...group,
      children: [...group.children, createDefaultRule(rules)],
    });
  };

  const addSubGroup = () => {
    const nextCombiner: 'and' | 'or' = group.combiner === 'and' ? 'or' : 'and';
    onChange({
      ...group,
      children: [
        ...group.children,
        {
          combiner: nextCombiner,
          children: rules.length > 0 ? [createDefaultRule(rules)] : [],
        },
      ],
    });
  };

  return (
    <div className="fg-qb-group" data-depth={depth}>
      <div className="fg-qb-group-header">
        <div className="fg-cell-line">
          <span className="fg-fo-label">{t('match', 'Match')}</span>
          <div className="fg-btn-group" role="group" aria-label={t('match', 'Match')}>
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              data-color={group.combiner === 'and' ? 'primary' : undefined}
              disabled={disabled}
              onClick={() => onChange({ ...group, combiner: 'and' })}
            >
              {t('match_all', 'All rules')}
            </button>
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              data-color={group.combiner === 'or' ? 'primary' : undefined}
              disabled={disabled}
              onClick={() => onChange({ ...group, combiner: 'or' })}
            >
              {t('match_any', 'Any rule')}
            </button>
          </div>
        </div>

        <div className="fg-ta-toolbar-group">
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            disabled={disabled || rules.length === 0}
            onClick={addRule}
          >
            <FilagoIcon name="heroicon-o-plus" size={13} />
            <span>{t('add_rule', 'Add rule')}</span>
          </button>
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            disabled={disabled || rules.length === 0}
            onClick={addSubGroup}
          >
            <FilagoIcon name="heroicon-o-squares-2x2" size={13} />
            <span>{t('add_group', 'Add group')}</span>
          </button>
          {onRemove && (
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              data-color="danger"
              disabled={disabled}
              aria-label={t('remove_group', 'Remove group')}
              onClick={onRemove}
            >
              <FilagoIcon name="heroicon-o-trash" size={13} />
            </button>
          )}
        </div>
      </div>

      {group.children.length === 0 ? (
        <p className="fg-muted">{t('no_rules', 'There are no rules yet.')}</p>
      ) : (
        <div className="fg-qb-children">
          {group.children.map((child, idx) =>
            isGroupNode(child) ? (
              <QueryBuilderGroupEditor
                key={`grp-${depth}-${idx}`}
                group={child}
                rules={rules}
                disabled={disabled}
                depth={depth + 1}
                onChange={(nextGrp) => updateChild(idx, nextGrp)}
                onRemove={() => removeChild(idx)}
              />
            ) : (
              <QueryBuilderRuleRow
                key={`rule-${depth}-${idx}`}
                ruleNode={child}
                rules={rules}
                ruleConfig={ruleMap.get(child.key) ?? rules[0]}
                disabled={disabled}
                onChange={(nextRule) => updateChild(idx, nextRule)}
                onRemove={() => removeChild(idx)}
              />
            ),
          )}
        </div>
      )}
    </div>
  );
}

function parseList(text: string): string[] {
  return text
    .split(',')
    .map((part) => part.trim())
    .filter(Boolean);
}

/** Edits a list as comma-separated text. It keeps the text as typed, so that a comma stays. */
function ListValueInput({
  values,
  disabled,
  onChange,
}: {
  values: string[];
  disabled: boolean;
  onChange: (next: string[]) => void;
}) {
  const t = useTranslate();
  const [text, setText] = useState(values.join(', '));
  const shown = parseList(text).join() === values.join() ? text : values.join(', ');
  return (
    <input
      type="text"
      className="fg-fo-input"
      aria-label={t('comma_separated_values', 'Values, with a comma between them')}
      disabled={disabled}
      value={shown}
      onChange={(e) => {
        setText(e.target.value);
        onChange(parseList(e.target.value));
      }}
    />
  );
}

interface RuleRowProps {
  ruleNode: QueryBuilderRuleNode;
  rules: QueryBuilderRuleConfig[];
  ruleConfig?: QueryBuilderRuleConfig;
  disabled: boolean;
  onChange: (next: QueryBuilderRuleNode) => void;
  onRemove: () => void;
}

function QueryBuilderRuleRow({
  ruleNode,
  rules,
  ruleConfig,
  disabled,
  onChange,
  onRemove,
}: RuleRowProps) {
  const t = useTranslate();
  const operators = ruleConfig?.operators ?? ['eq', 'neq', 'contains', 'null', 'not_null'];
  const activeOp = operators.includes(ruleNode.operator) ? ruleNode.operator : operators[0] ?? 'eq';
  const kind = ruleConfig?.kind ?? 'text';
  const isValueless = VALUELESS_OPERATORS.has(activeOp);

  const setValue = (value: unknown) => onChange({ ...ruleNode, operator: activeOp, value });
  const parseInput = (raw: string) => (kind === 'number' && raw !== '' ? Number(raw) : raw);

  const renderValueEditor = () => {
    if (isValueless) {
      return null;
    }

    if (activeOp === 'between') {
      const pair = Array.isArray(ruleNode.value) ? ruleNode.value : ['', ''];
      const low = pair[0] ?? '';
      const high = pair[1] ?? '';
      const inputType = kind === 'date' ? 'date' : kind === 'number' ? 'number' : 'text';
      return (
        <div className="fg-qb-between">
          <input
            type={inputType}
            className="fg-fo-input"
            aria-label={t('from', 'From')}
            placeholder={t('from', 'From')}
            disabled={disabled}
            value={String(low)}
            onChange={(e) => setValue([parseInput(e.target.value), high])}
          />
          <span className="fg-muted">–</span>
          <input
            type={inputType}
            className="fg-fo-input"
            aria-label={t('to', 'To')}
            placeholder={t('to', 'To')}
            disabled={disabled}
            value={String(high)}
            onChange={(e) => setValue([low, parseInput(e.target.value)])}
          />
        </div>
      );
    }

    if (activeOp === 'in' || activeOp === 'not_in') {
      const selected = Array.isArray(ruleNode.value)
        ? ruleNode.value.map(String)
        : ruleNode.value
          ? parseList(String(ruleNode.value))
          : [];
      if (ruleConfig?.options && ruleConfig.options.length > 0) {
        return (
          <div className="fg-qb-multi" role="group" aria-label={t('values', 'Values')}>
            {ruleConfig.options.map((opt) => {
              const isChecked = selected.includes(opt.value);
              return (
                <label key={opt.value} className="fg-qb-chip-option">
                  <input
                    type="checkbox"
                    disabled={disabled || opt.disabled}
                    checked={isChecked}
                    onChange={(e) => {
                      setValue(
                        e.target.checked
                          ? [...selected, opt.value]
                          : selected.filter((v) => v !== opt.value),
                      );
                    }}
                  />
                  <span>{opt.label}</span>
                </label>
              );
            })}
          </div>
        );
      }
      return (
        <ListValueInput values={selected} disabled={disabled} onChange={setValue} />
      );
    }

    if (kind === 'select' && ruleConfig?.options && ruleConfig.options.length > 0) {
      return (
        <select
          className="fg-fo-input"
          aria-label={t('value', 'Value')}
          disabled={disabled}
          value={String(ruleNode.value ?? '')}
          onChange={(e) => setValue(e.target.value)}
        >
          <option value="">{t('select_option', 'Select an option')}</option>
          {ruleConfig.options.map((opt) => (
            <option key={opt.value} value={opt.value} disabled={opt.disabled}>
              {opt.label}
            </option>
          ))}
        </select>
      );
    }

    if (kind === 'boolean') {
      const boolStr =
        ruleNode.value === false || ruleNode.value === 'false' || ruleNode.value === 0
          ? 'false'
          : 'true';
      return (
        <select
          className="fg-fo-input"
          aria-label={t('value', 'Value')}
          disabled={disabled}
          value={boolStr}
          onChange={(e) => setValue(e.target.value === 'true')}
        >
          <option value="true">{t('yes', 'Yes')}</option>
          <option value="false">{t('no', 'No')}</option>
        </select>
      );
    }

    if (kind === 'date') {
      return (
        <input
          type="date"
          className="fg-fo-input"
          aria-label={t('value', 'Value')}
          disabled={disabled}
          value={String(ruleNode.value ?? '')}
          onChange={(e) => setValue(e.target.value)}
        />
      );
    }

    if (kind === 'number') {
      return (
        <input
          type="number"
          className="fg-fo-input"
          aria-label={t('value', 'Value')}
          disabled={disabled}
          value={ruleNode.value === undefined || ruleNode.value === null ? '' : String(ruleNode.value)}
          onChange={(e) => setValue(parseInput(e.target.value))}
        />
      );
    }

    return (
      <input
        type="text"
        className="fg-fo-input"
        aria-label={t('value', 'Value')}
        placeholder={t('value', 'Value')}
        disabled={disabled}
        value={String(ruleNode.value ?? '')}
        onChange={(e) => setValue(e.target.value)}
      />
    );
  };

  return (
    <div className="fg-qb-rule">
      <select
        className="fg-fo-input"
        aria-label={t('column', 'Column')}
        disabled={disabled}
        value={ruleNode.key}
        onChange={(e) => {
          const nextCfg = rules.find((r) => r.column === e.target.value);
          const nextOp = nextCfg?.operators[0] ?? 'eq';
          onChange({
            key: e.target.value,
            operator: nextOp,
            value: defaultValueFor(nextCfg, nextOp),
          });
        }}
      >
        {rules.map((r) => (
          <option key={r.column} value={r.column}>
            {r.label}
          </option>
        ))}
      </select>

      <select
        className="fg-fo-input"
        aria-label={t('operator', 'Operator')}
        disabled={disabled}
        value={activeOp}
        onChange={(e) => {
          const nextOp = e.target.value;
          const prevWasMulti = activeOp === 'in' || activeOp === 'not_in';
          const nextIsMulti = nextOp === 'in' || nextOp === 'not_in';
          const prevWasBetween = activeOp === 'between';
          const nextIsBetween = nextOp === 'between';
          const resetVal =
            VALUELESS_OPERATORS.has(nextOp) ||
            prevWasMulti !== nextIsMulti ||
            prevWasBetween !== nextIsBetween;
          onChange({
            ...ruleNode,
            operator: nextOp,
            value: resetVal ? defaultValueFor(ruleConfig, nextOp) : ruleNode.value,
          });
        }}
      >
        {operators.map((op) => (
          <option key={op} value={op}>
            {operatorLabel(t, op)}
          </option>
        ))}
      </select>

      <div className="fg-qb-value">{renderValueEditor()}</div>

      <button
        type="button"
        className="fg-ac-btn fg-icon-btn fg-btn-xs"
        aria-label={t('remove_rule', 'Remove rule')}
        disabled={disabled}
        onClick={onRemove}
      >
        <FilagoIcon name="heroicon-o-x-mark" size={14} />
      </button>
    </div>
  );
}
