import { isPrivilegedUserRole, type PrivilegedUserRole, userRoleLabel } from '../users/roles';

interface Props {
  role?: string | null;
}

export function UserRoleTag({ role }: Props) {
  const label = userRoleLabel(role);
  if (!label || !isPrivilegedUserRole(role)) {
    return null;
  }

  return (
    <span className={`user-role-tag user-role-tag-${role}`} aria-label={`${label} role`}>
      <span className="user-role-tag-icon" aria-hidden="true">
        <RoleTagIcon role={role} />
      </span>
      <span className="user-role-tag-label">{label}</span>
      {role === 'owner' && (
        <span className="user-role-tag-trail-sparkle" aria-hidden="true">
          <svg viewBox="0 0 12 12" fill="currentColor">
            <path d="M6 0.6 7 4.7 11.4 6 7 7.3 6 11.4 5 7.3 0.6 6 5 4.7Z" />
          </svg>
        </span>
      )}
    </span>
  );
}

function RoleTagIcon({ role }: { role: PrivilegedUserRole }) {
  if (role === 'moderator') {
    return (
      <svg className="user-role-tag-svg" viewBox="0 0 48 48" fill="none" aria-hidden="true">
        <path
          className="user-role-tag-shield-bg"
          d="M24 4 41.5 10v9.4c0 11.4-7 19-17.5 23.4C13.5 38.4 6.5 30.8 6.5 19.4V10L24 4Z"
        />
        <g className="user-role-tag-duck-face" transform="translate(8.4 9.4) scale(0.62)">
          <circle className="user-role-tag-face-shadow" cx="23.4" cy="27.5" r="13.4" />
          <circle className="user-role-tag-face" cx="22.8" cy="26.8" r="12.2" />
          <path
            className="user-role-tag-bill"
            d="M30.4 27.6c3.6-.5 7.2.2 9.1 1.9-1.8 2-5.7 2.9-9.3 2l-3.5-.9c-1.3-.3-1.5-2.1-.2-2.7l3.9-.3Z"
          />
          <path className="user-role-tag-bill-shadow" d="M31 31c2.6.4 5.4-.1 7.6-1.4-1.8 2-5.8 2.8-9.4 1.8L31 31Z" />
          <circle className="user-role-tag-eye" cx="18.9" cy="24.5" r="2" />
          <circle className="user-role-tag-eye-shine" cx="18.2" cy="23.8" r="0.6" />
        </g>
        <path
          className="user-role-tag-shield"
          d="M24 4 41.5 10v9.4c0 11.4-7 19-17.5 23.4C13.5 38.4 6.5 30.8 6.5 19.4V10L24 4Z"
        />
      </svg>
    );
  }

  if (role === 'admin') {
    return (
      <svg className="user-role-tag-svg" viewBox="0 0 48 48" fill="none" aria-hidden="true">
        <g className="user-role-tag-clapper">
          <rect x="5" y="17" width="38" height="25" rx="2.4" />
          <path d="M4.6 12.3 43.4 6.5l1.4 8.4L6 20.7Z" />
          <path d="m11 12.4 6.4-1 4.4 6-6.4 1Z" />
          <path d="m24.2 10.4 6.4-1 4.4 6-6.4 1Z" />
          <path d="m37.4 8.4 5.4-.9 1.6 8L38 16.4Z" />
        </g>
        <g className="user-role-tag-duck-face" transform="translate(8.6 13.4) scale(0.6)">
          <circle className="user-role-tag-face-shadow" cx="23.4" cy="27.5" r="13.4" />
          <circle className="user-role-tag-face" cx="22.8" cy="26.8" r="12.2" />
          <path
            className="user-role-tag-bill"
            d="M30.4 27.6c3.6-.5 7.2.2 9.1 1.9-1.8 2-5.7 2.9-9.3 2l-3.5-.9c-1.3-.3-1.5-2.1-.2-2.7l3.9-.3Z"
          />
          <path className="user-role-tag-bill-shadow" d="M31 31c2.6.4 5.4-.1 7.6-1.4-1.8 2-5.8 2.8-9.4 1.8L31 31Z" />
          <circle className="user-role-tag-eye" cx="18.9" cy="24.5" r="2" />
          <circle className="user-role-tag-eye-shine" cx="18.2" cy="23.8" r="0.6" />
        </g>
      </svg>
    );
  }

  return (
    <svg className="user-role-tag-svg" viewBox="0 0 48 48" fill="none" aria-hidden="true">
      <g className="user-role-tag-duck-face">
        <circle className="user-role-tag-face-shadow" cx="23.4" cy="27.5" r="13.4" />
        <circle className="user-role-tag-face" cx="22.8" cy="26.8" r="12.2" />
        <path
          className="user-role-tag-bill"
          d="M30.4 27.6c3.6-.5 7.2.2 9.1 1.9-1.8 2-5.7 2.9-9.3 2l-3.5-.9c-1.3-.3-1.5-2.1-.2-2.7l3.9-.3Z"
        />
        <path className="user-role-tag-bill-shadow" d="M31 31c2.6.4 5.4-.1 7.6-1.4-1.8 2-5.8 2.8-9.4 1.8L31 31Z" />
        <circle className="user-role-tag-eye" cx="18.9" cy="24.5" r="2" />
        <circle className="user-role-tag-eye-shine" cx="18.2" cy="23.8" r="0.6" />
      </g>
      <g className="user-role-tag-crown">
        <path
          className="user-role-tag-crown-points"
          d="M11.6 17.4 15.2 8.2c.3-.9 1.6-1.1 2.1-.2l4.7 6c.5.6 1.4.6 1.8 0l5.3-6.7c.6-.8 1.9-.6 2.2.4l3.5 9.7H11.6Z"
        />
        <path
          className="user-role-tag-crown-band"
          d="M12.6 16.5h22.8v5.2c0 .7-.6 1.3-1.3 1.3H13.9c-.7 0-1.3-.6-1.3-1.3v-5.2Z"
        />
        <circle className="user-role-tag-crown-gem" cx="16.4" cy="8.4" r="1.8" />
        <circle className="user-role-tag-crown-gem" cx="31.4" cy="7.4" r="1.8" />
        <circle className="user-role-tag-crown-gem user-role-tag-crown-gem-center" cx="24" cy="14.5" r="1.7" />
      </g>
      <g className="user-role-tag-sparkle">
        <path d="M40 6.4 41.1 9.7 44.4 10.8 41.1 11.9 40 15.2 38.9 11.9 35.6 10.8 38.9 9.7Z" />
        <path d="M6.6 32.6 7.4 35 9.8 35.8 7.4 36.6 6.6 39 5.8 36.6 3.4 35.8 5.8 35Z" />
      </g>
    </svg>
  );
}
