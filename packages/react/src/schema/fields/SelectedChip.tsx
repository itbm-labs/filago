import React from 'react';
import type { SelectOption } from '@filago/core';
import { FilagoIcon } from '../../components/Icon.js';
import { useTranslate } from '../../i18n.js';

/** A selected option or tag. It has a remove button when onRemove is set. */
export function SelectedChip({
  option: { label, icon, color = 'primary' },
  onRemove,
}: {
  option: Pick<SelectOption, 'label' | 'icon' | 'color'>;
  onRemove?: () => void;
}) {
  const t = useTranslate();
  return (
    <span className="fg-ta-badge fg-select-chip" data-color={color}>
      {icon && <FilagoIcon name={icon} size={13} />}
      <span>{label}</span>
      {onRemove && (
        <button
          type="button"
          className="fg-chip-remove"
          aria-label={t('remove_item', 'Remove :item', { item: label })}
          onClick={onRemove}
        >
          <FilagoIcon name="heroicon-o-x-mark" size={12} />
        </button>
      )}
    </span>
  );
}
