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
    </span>
  );
}

function RoleTagIcon({ role }: { role: PrivilegedUserRole }) {
  return (
    <svg className="user-role-tag-svg" viewBox="0 0 48 48" fill="none" aria-hidden="true">
      {role === 'moderator' && (
        <path
          className="user-role-tag-shield"
          d="M24 5.2 38 10.8v10.1c0 10.4-5.1 17.2-14 21.4-8.9-4.2-14-11-14-21.4V10.8L24 5.2Z"
        />
      )}
      {role === 'admin' && (
        <g className="user-role-tag-clapper">
          <path d="M10.2 14.2 35.3 7.5l1.7 6.4-25.1 6.7-1.7-6.4Z" />
          <path d="m13.1 13.5 5.2-1.4 4.1 4-5.2 1.4-4.1-4Z" />
          <path d="m22.8 10.9 5.2-1.4 4.1 4-5.2 1.4-4.1-4Z" />
          <path d="M12.2 20.2h25.2v6.6H12.2v-6.6Z" />
        </g>
      )}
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
      {role === 'owner' && (
        <g className="user-role-tag-crown">
          <path
            className="user-role-tag-crown-points"
            d="M12.8 18.3 16 9.9c.3-.8 1.4-1 1.9-.2l4.5 5.4c.4.5 1.2.5 1.6 0l5-6.1c.6-.7 1.7-.5 2 .4l3.2 8.9H12.8Z"
          />
          <path
            className="user-role-tag-crown-band"
            d="M13.6 17.4h19.6v4.7c0 .6-.5 1.1-1.1 1.1H14.7c-.6 0-1.1-.5-1.1-1.1v-4.7Z"
          />
          <circle className="user-role-tag-crown-gem" cx="16.9" cy="10.1" r="1.5" />
          <circle className="user-role-tag-crown-gem" cx="30" cy="9.2" r="1.5" />
          <circle className="user-role-tag-crown-gem user-role-tag-crown-gem-center" cx="23.4" cy="15.4" r="1.4" />
        </g>
      )}
    </svg>
  );
}
