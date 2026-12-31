/**
 * @fileoverview Strict TypeScript view models aligned with idl/admin/v1/admin.proto.
 * Replace with re-exported generated protobuf types after running `pb-to-ts`.
 */

export type SkillOriginKey = 'all' | 'user_prompt' | 'tool_action' | 'assistant_output';

export type JobStatus = 'draft' | 'published' | 'closed';

export interface AdminJobRow {
  readonly jobId: string;
  readonly title: string;
  readonly company: string;
  readonly city: string;
  readonly remote: boolean;
  readonly salaryRange: string;
  readonly tags: readonly string[];
  readonly status: JobStatus;
  readonly source: string;
  readonly updatedAt: string;
}

export interface AdminUserRow {
  readonly userId: string;
  readonly email: string;
  readonly isGuest: boolean;
  readonly skillCount: number;
  readonly activeAgents: readonly string[];
  readonly lastActiveAt: string;
}

export interface UserSkillRow {
  readonly keyword: string;
  readonly category: string;
  readonly score7d: number;
  readonly score30d: number;
  readonly totalHits: number;
  readonly originBreakdown: Readonly<Record<Exclude<SkillOriginKey, 'all'>, number>>;
  readonly sourceBreakdown: Readonly<Record<string, number>>;
  readonly pinned: boolean;
  readonly muted: boolean;
}

export interface AgentRegistryRow {
  readonly agentId: string;
  readonly displayName: string;
  readonly icon: string;
  readonly enabled: boolean;
  readonly sortOrder: number;
  readonly activeUsers: number;
  readonly updatedAt: string;
}

export interface AuditLogRow {
  readonly id: number;
  readonly username: string;
  readonly action: string;
  readonly targetId: string;
  readonly summary: string;
  readonly createdAt: string;
}
