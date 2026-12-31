/**
 * @fileoverview Strict RBAC permission helper shared by server and client components.
 */

export type AdminPermission =
  | '*'
  | 'job:read'
  | 'job:write'
  | 'job:delete'
  | 'user:read'
  | 'profile:read'
  | 'agent:read'
  | 'agent:write'
  | 'rbac:manage'
  | 'audit:read';

export function hasPermission(granted: readonly string[], required: AdminPermission): boolean {
  return granted.includes('*') || granted.includes(required);
}
