export type UserRole = 'user' | 'moderator' | 'admin' | 'owner';

export type PrivilegedUserRole = Exclude<UserRole, 'user'>;

export function userRoleLabel(role: string | null | undefined): string | null {
  switch (role) {
    case 'moderator':
      return 'Moderator';
    case 'admin':
      return 'Admin';
    case 'owner':
      return 'Owner';
    default:
      return null;
  }
}

export function isPrivilegedUserRole(role: string | null | undefined): role is PrivilegedUserRole {
  return role === 'moderator' || role === 'admin' || role === 'owner';
}
