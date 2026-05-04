import { isPrivilegedUserRole, userRoleLabel } from '../users/roles';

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
      {label}
    </span>
  );
}
