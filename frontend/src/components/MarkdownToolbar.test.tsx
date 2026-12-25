import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useRef, useState } from 'react';
import { expect, test } from 'vitest';
import { MarkdownToolbar } from './MarkdownToolbar';

test('leaves the draft alone and explains when formatting would exceed the limit', async () => {
  const user = userEvent.setup();
  render(<Editor />);
  const textarea = screen.getByRole<HTMLTextAreaElement>('textbox');
  textarea.setSelectionRange(0, 5);

  await user.click(screen.getByRole('button', { name: 'Bold' }));
  expect(textarea).toHaveValue('hello wonderful');
  expect(screen.getByRole('alert')).toHaveTextContent('Not enough characters left');

  await user.clear(textarea);
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  await user.click(screen.getByRole('button', { name: 'Bold' }));
  expect(textarea).toHaveValue('**bold text**');
});

function Editor() {
  const [value, setValue] = useState('hello wonderful');
  const ref = useRef<HTMLTextAreaElement>(null);
  return (
    <>
      <textarea ref={ref} value={value} onChange={(event) => setValue(event.currentTarget.value)} />
      <MarkdownToolbar textareaRef={ref} value={value} onChange={setValue} maxLength={15} />
    </>
  );
}
