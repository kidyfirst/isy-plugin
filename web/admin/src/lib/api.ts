/**
 * @fileoverview Singleton HTTP POST binary Protobuf client for app/admin.
 * Base URL is loaded from NEXT_PUBLIC_ADMIN_API_URL (.env.local / deployment env).
 */

import { AdminServiceHttpClient } from '@/generated/services/admin-service.service';
import { HttpProtoTransport } from '@isy/pb-to-ts';

const TOKEN_STORAGE_KEY = 'isy_admin_token_v1';

export function getAdminApiBaseUrl(): string {
  const configured = process.env.NEXT_PUBLIC_ADMIN_API_URL?.trim();
  return configured !== undefined && configured.length > 0 ? configured : 'http://127.0.0.1:8001';
}

export function getAdminToken(): string {
  if (typeof window === 'undefined') {
    return '';
  }
  try {
    return window.localStorage.getItem(TOKEN_STORAGE_KEY) ?? '';
  } catch {
    return '';
  }
}

export function setAdminToken(token: string): void {
  if (typeof window === 'undefined') {
    return;
  }
  try {
    window.localStorage.setItem(TOKEN_STORAGE_KEY, token);
  } catch {
    // Ignore storage errors in restricted environments.
  }
}

export function clearAdminToken(): void {
  if (typeof window === 'undefined') {
    return;
  }
  try {
    window.localStorage.removeItem(TOKEN_STORAGE_KEY);
  } catch {
    // Ignore storage errors.
  }
}

export function createAdminProtoTransport(baseUrl: string): HttpProtoTransport {
  return new HttpProtoTransport({
    baseUrl,
    debug: process.env.NODE_ENV !== 'production',
    getHeaders: (): Readonly<Record<string, string>> => {
      const token = getAdminToken();
      return token.length > 0 ? { Authorization: `Bearer ${token}` } : {};
    },
  });
}

/**
 * Checks whether an error represents an unauthenticated/expired session (code 502 NO_AUTH).
 */
export function isNoAuthError(err: unknown): boolean {
  return (
    typeof err === 'object' &&
    err !== null &&
    'code' in err &&
    (err as { readonly code?: unknown }).code === 502
  );
}

export const adminClient = new AdminServiceHttpClient(
  createAdminProtoTransport(getAdminApiBaseUrl()),
);
