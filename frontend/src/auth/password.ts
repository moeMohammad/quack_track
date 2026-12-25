export const PASSWORD_RULE = '8-120 characters with uppercase, lowercase, a number, and a symbol';

// Mirrors validateStrongPassword in backend/internal/app/service.go.
export function isStrongPassword(password: string) {
  const byteLength = new TextEncoder().encode(password).length;
  return (
    byteLength >= 8 &&
    byteLength <= 120 &&
    [/\p{Lu}/u, /\p{Ll}/u, /\p{Nd}/u, /[^\p{L}\p{Nd}]/u].every((required) => required.test(password))
  );
}
