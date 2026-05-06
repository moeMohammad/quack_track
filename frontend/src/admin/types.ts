import type { Announcement, AnnouncementPlacement, AnnouncementStatus } from '../announcements/api';
import type { PagedResponse } from '../types';
import type { UserRole } from '../users/roles';

export type AdminPeriod = 'lifetime' | '365d' | '30d' | '7d';
export type AdminReportTargetType = 'post' | 'review' | 'comment' | 'user';
export type AdminReportAction = 'dismiss' | 'mark_reviewed' | 'delete_content' | 'warn_user' | 'suspend_user' | 'ban_user';

export interface AdminMetricCounts {
  users: number;
  activeUsers: number;
  suspendedUsers: number;
  bannedUsers: number;
  verifiedUsers: number;
  posts: number;
  reviews: number;
  comments: number;
  reports: number;
  libraryEntries: number;
  favorites: number;
  collections: number;
  activeSessions: number;
  announcements: number;
}

export interface AdminModerationSummary {
  openReports: number;
  actionedReports: number;
  dismissedReports: number;
  warnings: number;
  suspensions: number;
  bans: number;
  unbans: number;
  bannedAccountsPastAppeal: number;
}

export interface AdminTopMedia {
  mediaType: 'movie' | 'tv';
  tmdbId: number;
  title: string;
  posterPath: string | null;
  count: number;
}

export interface AdminTopUser {
  id: string;
  username: string;
  role: UserRole;
  avatarUrl: string | null;
  count: number;
}

export interface AdminTopReportTarget {
  targetType: AdminReportTargetType;
  targetId: string;
  reportCount: number;
  preview: string | null;
}

export interface AdminStats {
  period: AdminPeriod;
  counts: AdminMetricCounts;
  mostReviewedShows: AdminTopMedia[];
  mostReviewedMovies: AdminTopMedia[];
  mostFavoritedShows: AdminTopMedia[];
  mostFavoritedMovies: AdminTopMedia[];
  mostPostedMedia: AdminTopMedia[];
  mostActiveUsers: AdminTopUser[];
  highestReportTargets: AdminTopReportTarget[];
  moderation: AdminModerationSummary;
}

export interface AdminUserDetail {
  id: string;
  username: string;
  email: string;
  role: UserRole;
  accountStatus: 'active' | 'suspended' | 'banned';
  emailVerified: boolean;
  createdAt: string;
  suspendedUntil: string | null;
  banDeleteAfter: string | null;
  moderationReason: string | null;
  warningCount: number;
  activeSessionCount: number;
}

export interface AdminActor {
  id: string;
  username: string;
  role?: UserRole;
  avatarUrl: string | null;
}

export interface AdminReportEntry {
  id: string;
  reporter: AdminActor | null;
  reason: string;
  status: string;
  createdAt: string;
}

export interface AdminReportMedia {
  mediaType: 'movie' | 'tv';
  tmdbId: number;
  title: string;
  posterPath: string | null;
}

export interface AdminReportTarget {
  targetType: AdminReportTargetType;
  targetId: string;
  title: string;
  body: string | null;
  status: string;
  url: string | null;
  author: AdminActor | null;
  media: AdminReportMedia | null;
  reviewTargetType: string | null;
  seasonNumber: number | null;
  episodeNumber: number | null;
  createdAt: string | null;
  deletedAt: string | null;
}

export interface AdminReportGroup {
  targetType: AdminReportTargetType;
  targetId: string;
  status: string;
  reportCount: number;
  firstReportedAt: string;
  latestReportedAt: string;
  targetPreview: string | null;
  target: AdminReportTarget | null;
  targetOwner: AdminActor | null;
  reports: AdminReportEntry[];
}

export interface AdminAuditLog {
  id: string;
  actorId: string | null;
  actorUsername: string | null;
  actorRole: UserRole;
  actionType: string;
  targetType: string;
  targetId: string | null;
  reason: string | null;
  metadata: Record<string, unknown>;
  ipAddress: string | null;
  userAgent: string | null;
  createdAt: string;
}

export interface AdminUserActionInput {
  reason: string;
  suspendedUntil?: string | null;
}

export interface AdminReportActionInput {
  targetType: AdminReportTargetType;
  targetId: string;
  action: AdminReportAction;
  reason: string;
  suspendedUntil?: string | null;
}

export interface AdminAnnouncementInput {
  title: string;
  body: string;
  placements: AnnouncementPlacement[];
  status?: AnnouncementStatus;
  startsAt?: string | null;
  expiresAt?: string | null;
}

export type AdminReportGroupPage = PagedResponse<AdminReportGroup>;
export type AdminAuditPage = PagedResponse<AdminAuditLog>;
export type { Announcement };
