/** Sets the value of a controlled textarea and then the selection, which React would lose. */
export function setTextAndSelection(
  textarea: HTMLTextAreaElement,
  set: (value: string) => void,
  value: string,
  start: number,
  end = start,
): void {
  set(value);
  requestAnimationFrame(() => {
    textarea.focus();
    textarea.setSelectionRange(start, end);
  });
}
