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

export function userRoleRank(role: string | null | undefined): number {
  switch (role) {
    case 'owner':
      return 3;
    case 'admin':
      return 2;
    case 'moderator':
      return 1;
    default:
      return 0;
  }
}

export function canModerateRole(actorRole: string | null | undefined, targetRole: string | null | undefined): boolean {
  return userRoleRank(actorRole) > userRoleRank(targetRole);
}
