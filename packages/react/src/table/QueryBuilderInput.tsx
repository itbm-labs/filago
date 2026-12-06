import React from 'react';
import type { SelectOption } from '@filago/core';
import { FilagoIcon } from '../components/Icon.js';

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

const OPERATOR_LABELS: Record<string, string> = {
  eq: 'equals',
  neq: 'does not equal',
  contains: 'contains',
  not_contains: 'does not contain',
  starts_with: 'starts with',
  ends_with: 'ends with',
  gt: 'greater than',
  gte: 'greater than or equal',
  lt: 'less than',
  lte: 'less than or equal',
  between: 'between',
  in: 'is any of',
  not_in: 'is none of',
  is_true: 'is true',
  is_false: 'is false',
  date_eq: 'is on date',
  date_gt: 'is after',
  date_lt: 'is before',
  null: 'is empty',
  not_null: 'is not empty',
};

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
  const root = normalizeRootGroup(value);

  return (
    <div className="fg-qb" aria-label={label ?? 'Query builder'}>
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
        <div style={{ display: 'inline-flex', alignItems: 'center', gap: '0.35rem' }}>
          <span style={{ fontSize: '0.75rem', fontWeight: 600, opacity: 0.75 }}>Match</span>
          <div className="fg-btn-group" role="group" aria-label="Rule combiner">
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              data-color={group.combiner === 'and' ? 'primary' : undefined}
              disabled={disabled}
              onClick={() => onChange({ ...group, combiner: 'and' })}
            >
              AND
            </button>
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              data-color={group.combiner === 'or' ? 'primary' : undefined}
              disabled={disabled}
              onClick={() => onChange({ ...group, combiner: 'or' })}
            >
              OR
            </button>
          </div>
        </div>

        <div style={{ display: 'inline-flex', gap: '0.35rem', flexWrap: 'wrap' }}>
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            disabled={disabled || rules.length === 0}
            onClick={addRule}
          >
            <FilagoIcon name="heroicon-o-plus" size={13} />
            <span>Add rule</span>
          </button>
          <button
            type="button"
            className="fg-ac-btn fg-btn-xs"
            disabled={disabled || rules.length === 0}
            onClick={addSubGroup}
          >
            <FilagoIcon name="heroicon-o-squares-2x2" size={13} />
            <span>Add group</span>
          </button>
          {onRemove && (
            <button
              type="button"
              className="fg-ac-btn fg-btn-xs"
              data-color="danger"
              disabled={disabled}
              aria-label="Remove group"
              onClick={onRemove}
            >
              <FilagoIcon name="heroicon-o-trash" size={13} />
            </button>
          )}
        </div>
      </div>

      {group.children.length === 0 ? (
        <p style={{ margin: '0.35rem 0 0', fontSize: '0.8125rem', opacity: 0.7 }}>
          No rules configured. Click &ldquo;Add rule&rdquo; to filter records.
        </p>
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
  const operators = ruleConfig?.operators ?? ['eq', 'neq', 'contains', 'null', 'not_null'];
  const activeOp = operators.includes(ruleNode.operator) ? ruleNode.operator : operators[0] ?? 'eq';
  const kind = ruleConfig?.kind ?? 'text';
  const isValueless = VALUELESS_OPERATORS.has(activeOp);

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
            aria-label="Minimum value"
            placeholder="From"
            disabled={disabled}
            value={String(low)}
            onChange={(e) => {
              const raw = e.target.value;
              const parsed = kind === 'number' && raw !== '' ? Number(raw) : raw;
              onChange({ ...ruleNode, operator: activeOp, value: [parsed, high] });
            }}
          />
          <span style={{ fontSize: '0.75rem', opacity: 0.7 }}>and</span>
          <input
            type={inputType}
            className="fg-fo-input"
            aria-label="Maximum value"
            placeholder="To"
            disabled={disabled}
            value={String(high)}
            onChange={(e) => {
              const raw = e.target.value;
              const parsed = kind === 'number' && raw !== '' ? Number(raw) : raw;
              onChange({ ...ruleNode, operator: activeOp, value: [low, parsed] });
            }}
          />
        </div>
      );
    }

    if (activeOp === 'in' || activeOp === 'not_in') {
      const selected = Array.isArray(ruleNode.value)
        ? ruleNode.value.map(String)
        : ruleNode.value
          ? String(ruleNode.value)
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean)
          : [];
      if (ruleConfig?.options && ruleConfig.options.length > 0) {
        return (
          <div className="fg-qb-multi" role="group" aria-label="Select values">
            {ruleConfig.options.map((opt) => {
              const isChecked = selected.includes(opt.value);
              return (
                <label key={opt.value} className="fg-qb-chip-option">
                  <input
                    type="checkbox"
                    disabled={disabled || opt.disabled}
                    checked={isChecked}
                    onChange={(e) => {
                      const next = e.target.checked
                        ? [...selected, opt.value]
                        : selected.filter((v) => v !== opt.value);
                      onChange({ ...ruleNode, operator: activeOp, value: next });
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
        <input
          type="text"
          className="fg-fo-input"
          aria-label="Comma-separated values"
          placeholder="val1, val2"
          disabled={disabled}
          value={selected.join(', ')}
          onChange={(e) =>
            onChange({
              ...ruleNode,
              operator: activeOp,
              value: e.target.value
                .split(',')
                .map((s) => s.trim())
                .filter(Boolean),
            })
          }
        />
      );
    }

    if (kind === 'select' && ruleConfig?.options && ruleConfig.options.length > 0) {
      return (
        <select
          className="fg-fo-input"
          aria-label="Rule value"
          disabled={disabled}
          value={String(ruleNode.value ?? '')}
          onChange={(e) => onChange({ ...ruleNode, operator: activeOp, value: e.target.value })}
        >
          <option value="">Select…</option>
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
          aria-label="Boolean value"
          disabled={disabled}
          value={boolStr}
          onChange={(e) =>
            onChange({ ...ruleNode, operator: activeOp, value: e.target.value === 'true' })
          }
        >
          <option value="true">True</option>
          <option value="false">False</option>
        </select>
      );
    }

    if (kind === 'date') {
      return (
        <input
          type="date"
          className="fg-fo-input"
          aria-label="Date value"
          disabled={disabled}
          value={String(ruleNode.value ?? '')}
          onChange={(e) => onChange({ ...ruleNode, operator: activeOp, value: e.target.value })}
        />
      );
    }

    if (kind === 'number') {
      return (
        <input
          type="number"
          className="fg-fo-input"
          aria-label="Numeric value"
          placeholder="0"
          disabled={disabled}
          value={ruleNode.value === undefined || ruleNode.value === null ? '' : String(ruleNode.value)}
          onChange={(e) => {
            const raw = e.target.value;
            onChange({
              ...ruleNode,
              operator: activeOp,
              value: raw === '' ? '' : Number(raw),
            });
          }}
        />
      );
    }

    return (
      <input
        type="text"
        className="fg-fo-input"
        aria-label="Rule value"
        placeholder="Value…"
        disabled={disabled}
        value={String(ruleNode.value ?? '')}
        onChange={(e) => onChange({ ...ruleNode, operator: activeOp, value: e.target.value })}
      />
    );
  };

  return (
    <div className="fg-qb-rule">
      <select
        className="fg-fo-input"
        aria-label="Column"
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
        aria-label="Operator"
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
            {OPERATOR_LABELS[op] ?? op}
          </option>
        ))}
      </select>

      <div className="fg-qb-value">{renderValueEditor()}</div>

      <button
        type="button"
        className="fg-ac-btn fg-icon-btn fg-btn-xs"
        aria-label="Remove rule"
        disabled={disabled}
        onClick={onRemove}
      >
        <FilagoIcon name="heroicon-o-x-mark" size={14} />
      </button>
    </div>
  );
}
