import { installDom } from './dom-setup.js';

installDom();
import { afterEach, describe, it } from 'node:test';
import assert from 'node:assert/strict';
import React, { useState } from 'react';
const { render, screen, cleanup, fireEvent, waitFor } = await import('@testing-library/react');
const { FilagoProvider, SchemaRenderer, TranslationsProvider, createFilagoReactApp } = await import(
  '../src/index.js'
);
const { formatColor, parseColor } = await import('../src/utils/color.js');
const { highlightCode } = await import('../src/utils/highlight.js');
const { schemaNode } = await import('./fixtures.js');

type SchemaNode = import('@filago/core').SchemaNode;
type State = Record<string, unknown>;
type RendererProps = Partial<React.ComponentProps<typeof SchemaRenderer>>;

afterEach(() => cleanup());

/** Renders a form that keeps its state. The result has the newest state and the blurs. */
function renderForm(nodes: SchemaNode[], initial: State = {}, props: RendererProps = {}) {
  const form = {
    state: initial,
    blurs: [] as State[],
    submits: 0,
    setProps: (_next: RendererProps) => {},
  };
  function Form() {
    const [state, setState] = useState(initial);
    const [extra, setExtra] = useState(props);
    form.setProps = setExtra;
    return (
      <form
        onSubmit={(event) => {
          event.preventDefault();
          form.submits += 1;
        }}
      >
        <SchemaRenderer
          nodes={nodes}
          state={state}
          onChange={(_path, _value, next) => {
            form.state = next;
            setState(next);
          }}
          onBlur={(_path, _node, current) => form.blurs.push(current)}
          {...extra}
        />
      </form>
    );
  }
  render(
    <FilagoProvider registry={createFilagoReactApp()}>
      <Form />
    </FilagoProvider>,
  );
  return form;
}

const cities = [
  { value: 'ams', label: 'Amsterdam' },
  { value: 'ber', label: 'Berlin', disabled: true },
  { value: 'cph', label: 'Copenhagen' },
];

describe('select field', () => {
  const select = (props: Record<string, unknown>) =>
    schemaNode({
      id: 'city',
      kind: 'select',
      path: 'city',
      label: 'City',
      props: { options: cities, searchable: true, ...props },
    });

  it('selects with the keyboard, skips disabled options, and returns the focus', () => {
    const form = renderForm([select({})]);
    const trigger = screen.getByRole('combobox', { name: /City/ });
    fireEvent.click(trigger);
    const search = screen.getByRole('combobox', { name: 'Search options' });
    fireEvent.keyDown(search, { key: 'ArrowDown' });
    fireEvent.keyDown(search, { key: 'ArrowDown' });
    assert.match(search.getAttribute('aria-activedescendant') ?? '', /opt_2$/);
    fireEvent.keyDown(search, { key: 'Enter' });
    assert.deepEqual(form.state, { city: 'cph' });
    assert.ok(document.activeElement === trigger);
    // The blur event has the new value, so a live field evaluates the right state.
    assert.deepEqual(form.blurs.at(-1), { city: 'cph' });
  });

  it('filters the options in the browser when the field has no server search', () => {
    const searches: string[] = [];
    renderForm([select({})], {}, {
      onSearchOptions: async (_path, search) => {
        searches.push(search);
        return [];
      },
    });
    fireEvent.click(screen.getByRole('combobox', { name: /City/ }));
    fireEvent.change(screen.getByLabelText('Search options'), { target: { value: 'amst' } });
    assert.equal(screen.getAllByRole('option').length, 1);
    assert.deepEqual(searches, []);
  });

  it('keeps the label of a selected option and shows a search error', async () => {
    const form = renderForm([select({ options: [], async_options: true, multiple: true })], {}, {
      onSearchOptions: async (_path, search) => {
        if (search) throw new Error('The search failed.');
        return cities;
      },
    });
    fireEvent.click(screen.getByRole('combobox', { name: /City/ }));
    fireEvent.click(await screen.findByText('Amsterdam'));
    assert.deepEqual(form.state, { city: ['ams'] });
    fireEvent.change(screen.getByLabelText('Search options'), { target: { value: 'x' } });
    await waitFor(() => assert.ok(screen.getByText('The search failed.')));
    assert.ok(screen.getByLabelText('Remove Amsterdam'));
  });
});

describe('fields', () => {
  it('connects each label, helper text, and error to its control', () => {
    renderForm(
      [
        schemaNode({ id: 'name', kind: 'text_input', path: 'name', label: 'Name', helper_text: 'Full name' }),
      ],
      {},
      { errors: { name: ['The name is required.'] } },
    );
    const input = screen.getByLabelText('Name');
    const described = (input.getAttribute('aria-describedby') ?? '')
      .split(' ')
      .map((id) => document.getElementById(id)?.textContent);
    assert.deepEqual(described, ['Full name', 'The name is required.']);
    assert.equal(input.getAttribute('aria-invalid'), 'true');
  });

  it('gives the same schema other element ids when a page shows it twice', () => {
    const node = schemaNode({ id: 'name', kind: 'text_input', path: 'name', label: 'Name' });
    renderForm([node]);
    renderForm([node]);
    const ids = screen.getAllByLabelText('Name').map((input) => input.id);
    assert.equal(new Set(ids).size, 2);
  });

  it('keeps empty rows of a key-value field and follows a value from elsewhere', () => {
    const form = renderForm(
      [schemaNode({ id: 'meta', kind: 'key_value', path: 'meta', props: { add_action_label: 'Add tag' } })],
      { meta: { size: 'L' } },
    );
    fireEvent.click(screen.getByText('Add tag'));
    assert.equal(screen.getAllByLabelText('Key').length, 2);
    fireEvent.change(screen.getAllByLabelText('Key')[1], { target: { value: 'color' } });
    assert.deepEqual(form.state, { meta: { size: 'L', color: '' } });
  });

  it('adds each tag of pasted text once', () => {
    const form = renderForm([schemaNode({ id: 'tags', kind: 'tags_input', path: 'tags', label: 'Tags' })]);
    const input = screen.getByLabelText('Tags');
    fireEvent.change(input, { target: { value: 'a, b, a,c' } });
    fireEvent.keyDown(input, { key: 'Enter' });
    assert.deepEqual(form.state, { tags: ['a', 'b', 'c'] });
    assert.equal(form.submits, 0);
  });

  it('keeps a file that the user adds while another file uploads', async () => {
    const form = renderForm(
      [
        schemaNode({ id: 'files', kind: 'file_upload', path: 'files', label: 'Files', props: { multiple: true, max_files: 2 } }),
      ],
      {},
      { onUpload: async (file) => `up_${file.name}` },
    );
    const add = (...names: string[]) =>
      fireEvent.change(screen.getByLabelText(/Files/), {
        target: { files: names.map((name) => new File(['x'], name)) },
      });
    add('a.txt', 'b.txt');
    await waitFor(() => assert.deepEqual(form.state, { files: ['up_a.txt', 'up_b.txt'] }));
    add('c.txt');
    assert.ok(screen.getByText('Maximum number of files: 2.'));
  });

  it('moves the calendar focus with the arrow keys, also to the next month', () => {
    const form = renderForm(
      [schemaNode({ id: 'day', kind: 'date_picker', path: 'day', label: 'Day', props: { max_date: '2026-04-02' } })],
      { day: '2026-03-31' },
    );
    fireEvent.click(screen.getByRole('button', { name: /Day/ }));
    assert.equal(document.activeElement?.textContent, '31');
    fireEvent.keyDown(document.activeElement!, { key: 'ArrowRight' });
    assert.ok(screen.getByText('April 2026'));
    fireEvent.click(screen.getByLabelText('3 April 2026'));
    assert.deepEqual(form.state, { day: '2026-03-31' });
    fireEvent.click(screen.getByLabelText('1 April 2026'));
    assert.deepEqual(form.state, { day: '2026-04-01' });
  });

  it('writes a color in the format of the field', () => {
    assert.equal(formatColor('#f59e0b', 'rgb'), 'rgb(245, 158, 11)');
    for (const format of ['rgb', 'rgba']) {
      assert.equal(parseColor(formatColor('#f59e0b', format)), '#f59e0b');
    }
    assert.equal(formatColor('#ff0000', 'hsl'), 'hsl(0, 100%, 50%)');
    assert.equal(parseColor('hsl(120, 100%, 25%)'), '#008000');
    assert.equal(parseColor('#abc'), '#aabbcc');
    assert.equal(parseColor('blue-ish'), null);
  });

  it('colors keywords only outside strings and escapes the code', () => {
    const html = highlightCode('return "return <b>"', 'go');
    assert.equal(html.match(/fg-tok-keyword/g)?.length, 1);
    assert.doesNotMatch(html, /<b>/);
  });
});

describe('layouts', () => {
  const field = (id: string) => schemaNode({ id, kind: 'text_input', path: id, label: id });

  it('opens the tab and the section of a field that gets an error', () => {
    const tab = (id: string, children: SchemaNode[]) => schemaNode({ id, kind: 'tab', label: id, children });
    const section = schemaNode({
      id: 'more',
      kind: 'section',
      label: 'More',
      collapsible: true,
      props: { collapsed: true },
      children: [field('zip')],
    });
    const form = renderForm([
      schemaNode({ id: 'tabs', kind: 'tabs', children: [tab('First', [field('name')]), tab('Second', [section])] }),
    ]);
    assert.ok(!screen.queryByLabelText('zip'));
    React.act(() => form.setProps({ errors: { zip: ['The zip is required.'] } }));
    assert.equal(screen.getByRole('tab', { selected: true }).textContent, 'Second');
    assert.ok(screen.getByText('The zip is required.'));
  });
});

describe('translations', () => {
  it('shows the texts and month names of the language of the panel', () => {
    render(
      <TranslationsProvider locale="fr" translations={{ select_date: 'Choisir une date' }}>
        <SchemaRenderer
          nodes={[
            schemaNode({ id: 'a', kind: 'date_picker', path: 'a', label: 'A' }),
            schemaNode({ id: 'b', kind: 'date_picker', path: 'b', label: 'B', props: { display_format: 'D MMMM' } }),
          ]}
          state={{ b: '2026-08-05' }}
        />
      </TranslationsProvider>,
    );
    assert.ok(screen.getByText('Choisir une date'));
    assert.ok(screen.getByText('5 août'));
  });
});
