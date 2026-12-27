import React from 'react';
import type { SchemaNode } from '@filago/core';
import { QueryBuilderInput, type QueryBuilderRuleConfig } from '../../table/QueryBuilderInput.js';
import { listProp, lockReadOnly, useField } from '../context.js';
import { CheckboxListField, RadioField, ToggleButtonsField } from './choices.js';
import { CodeEditorField } from './CodeEditorField.js';
import { DateField } from './DateField.js';
import { FieldFrame } from './FieldFrame.js';
import { FileUploadField } from './FileUploadField.js';
import {
  BooleanField,
  ColorPickerField,
  SliderField,
  TextareaField,
  TextInputField,
  UnknownField,
  WithInlineActions,
} from './inputs.js';
import { KeyValueField } from './KeyValueField.js';
import { MarkdownEditorField } from './MarkdownEditorField.js';
import { RichEditorField } from './RichEditorField.js';
import { SelectField } from './SelectField.js';
import { TableSelectField } from './TableSelectField.js';
import { TagsInputField } from './TagsInputField.js';

type FieldComponent = (props: { node: SchemaNode }) => React.ReactNode;

/** The component of each field kind that has one control. */
const CONTROLS: Record<string, FieldComponent> = {
  text_input: TextInputField,
  textarea: TextareaField,
  select: ({ node }) => (
    <WithInlineActions node={node}>
      <SelectField node={node} />
    </WithInlineActions>
  ),
  modal_table_select: TableSelectField,
  rich_editor: RichEditorField,
  markdown_editor: MarkdownEditorField,
  code_editor: CodeEditorField,
  tags_input: TagsInputField,
  slider: SliderField,
  color_picker: ColorPickerField,
  date_picker: DateField,
  datetime_picker: DateField,
  time_picker: DateField,
  file_upload: FileUploadField,
};

/** The component of each field kind that is a group of controls. */
const GROUPS: Record<string, FieldComponent> = {
  checkbox_list: CheckboxListField,
  radio: RadioField,
  toggle_buttons: ToggleButtonsField,
  key_value: KeyValueField,
  table_select: TableSelectField,
  query_builder: QueryBuilderField,
};

/** The kinds with a control that can be read-only, so that the user can still select its text. */
const READ_ONLY_KINDS = new Set([
  'text_input',
  'textarea',
  'rich_editor',
  'markdown_editor',
  'code_editor',
  'tags_input',
  'color_picker',
  'date_picker',
  'datetime_picker',
  'time_picker',
  'file_upload',
  'key_value',
]);

/** One form field with its label, helper text, and errors. */
export function FieldView({ node: field }: { node: SchemaNode }) {
  const node = READ_ONLY_KINDS.has(field.kind) ? field : lockReadOnly(field);
  if (node.kind === 'hidden') return <HiddenField node={node} />;
  if (node.kind === 'checkbox' || node.kind === 'toggle') return <BooleanField node={node} />;
  const Group = GROUPS[node.kind];
  const Control = Group ?? CONTROLS[node.kind] ?? UnknownField;
  return (
    <FieldFrame node={node} group={Boolean(Group)}>
      <Control node={node} />
    </FieldFrame>
  );
}

function HiddenField({ node }: { node: SchemaNode }) {
  const { path, value } = useField(node);
  return <input type="hidden" name={path} value={String(value ?? '')} />;
}

function QueryBuilderField({ node }: { node: SchemaNode }) {
  const { value, set } = useField(node);
  return (
    <QueryBuilderInput
      rules={listProp<QueryBuilderRuleConfig>(node, 'rules')}
      value={value}
      disabled={node.disabled}
      onChange={set}
    />
  );
}
