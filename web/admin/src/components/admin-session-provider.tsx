'use client';

import { AdminLoginRequest, GetAdminMeRequest } from '@/generated/proto/admin/v1/admin';
import { adminClient, clearAdminToken, getAdminToken, setAdminToken } from '@/lib/api';
import type * as React from 'react';
import { createContext, useCallback, useContext, useEffect, useState } from 'react';

export type AdminRoleCode = 'super_admin' | 'operator' | 'analyst';

export interface RolePreset {
  readonly role: AdminRoleCode;
  readonly label: string;
  readonly description: string;
  readonly allowedPages: readonly string[];
  readonly defaultRoute: string;
}

export const ROLE_PRESETS: Readonly<Record<AdminRoleCode, RolePreset>> = {
  super_admin: {
    role: 'super_admin',
    label: '超级管理员',
    description: '拥有全部功能与账号权限管理能力',
    allowedPages: ['总览', '职位管理', '用户画像', 'Agent 注册表', '账号与权限', '审计日志'],
    defaultRoute: '/',
  },
  operator: {
    role: 'operator',
    label: '运营/招聘管理员',
    description: '管理职位信息与 Agent 注册表',
    allowedPages: ['总览', '职位管理', 'Agent 注册表'],
    defaultRoute: '/',
  },
  analyst: {
    role: 'analyst',
    label: '普通用户（只读画像）',
    description: '仅可查看脱敏用户技能关键词与画像',
    allowedPages: ['用户画像'],
    defaultRoute: '/users',
  },
};

function toRoleCode(value: string): AdminRoleCode {
  if (value === 'super_admin' || value === 'operator' || value === 'analyst') {
    return value;
  }
  return 'analyst';
}

export interface AdminSessionState {
  readonly ready: boolean;
  readonly authenticated: boolean;
  readonly adminId: string;
  readonly username: string;
  readonly displayName: string;
  readonly role: AdminRoleCode;
  readonly permissions: readonly string[];
  readonly login: (username: string, password: string) => Promise<AdminRoleCode>;
  readonly logout: () => void;
}

const AdminSessionContext = createContext<AdminSessionState | null>(null);

interface AuthenticatedUser {
  readonly adminId: string;
  readonly username: string;
  readonly displayName: string;
  readonly role: AdminRoleCode;
  readonly permissions: readonly string[];
}

export function AdminSessionProvider({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  const [ready, setReady] = useState(false);
  const [user, setUser] = useState<AuthenticatedUser | null>(null);

  useEffect(() => {
    const token = getAdminToken();
    if (token.length === 0) {
      setReady(true);
      return;
    }

    let cancelled = false;
    adminClient
      .getAdminMe(GetAdminMeRequest.create({}))
      .then((account) => {
        if (cancelled) {
          return;
        }
        setUser({
          adminId: account.adminId,
          username: account.username,
          displayName: account.displayName,
          role: toRoleCode(account.role),
          permissions: account.permissions,
        });
      })
      .catch(() => {
        if (cancelled) {
          return;
        }
        clearAdminToken();
        setUser(null);
      })
      .finally(() => {
        if (!cancelled) {
          setReady(true);
        }
      });

    return () => {
      cancelled = true;
    };
  }, []);

  const login = useCallback(async (username: string, password: string): Promise<AdminRoleCode> => {
    const reply = await adminClient.adminLogin(AdminLoginRequest.create({ username, password }));
    const account = reply.account;
    if (reply.accessToken.length === 0 || account === undefined) {
      throw new Error('登录响应缺少凭证或账号信息');
    }
    const role = toRoleCode(account.role);
    setAdminToken(reply.accessToken);
    setUser({
      adminId: account.adminId,
      username: account.username,
      displayName: account.displayName,
      role,
      permissions: account.permissions,
    });
    return role;
  }, []);

  const logout = useCallback((): void => {
    clearAdminToken();
    setUser(null);
  }, []);

  const value: AdminSessionState = {
    ready,
    authenticated: user !== null,
    adminId: user?.adminId ?? '',
    username: user?.username ?? '',
    displayName: user?.displayName ?? '',
    role: user?.role ?? 'analyst',
    permissions: user?.permissions ?? [],
    login,
    logout,
  };

  return <AdminSessionContext.Provider value={value}>{children}</AdminSessionContext.Provider>;
}

export function useAdminSession(): AdminSessionState {
  const ctx = useContext(AdminSessionContext);
  if (ctx === null) {
    throw new Error('useAdminSession must be used inside AdminSessionProvider');
  }
  return ctx;
}
