export function absoluteShareUrl(url: string) {
  return new URL(url, window.location.origin).toString();
}

export async function copyShareUrl(url: string) {
  const absoluteUrl = absoluteShareUrl(url);
  if (navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(absoluteUrl);
      return true;
    } catch {
      // Fall through to the legacy copy path.
    }
  }

  return copyWithTemporarySelection(absoluteUrl);
}

export async function shareUrl(title: string, url: string) {
  void title;
  return copyShareUrl(url);
}

function copyWithTemporarySelection(value: string) {
  if (typeof document.execCommand !== 'function') {
    return false;
  }
  const textarea = document.createElement('textarea');
  textarea.value = value;
  textarea.setAttribute('readonly', '');
  textarea.style.position = 'fixed';
  textarea.style.top = '-1000px';
  textarea.style.opacity = '0';
  document.body.appendChild(textarea);
  textarea.select();
  textarea.setSelectionRange(0, value.length);
  try {
    return document.execCommand('copy');
  } finally {
    textarea.remove();
  }
}
