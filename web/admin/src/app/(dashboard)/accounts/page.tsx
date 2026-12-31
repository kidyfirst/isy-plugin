'use client';

import {
  type AdminRoleCode,
  ROLE_PRESETS,
  useAdminSession,
} from '@/components/admin-session-provider';
import { PermissionGate } from '@/components/permission-gate';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import {
  type AdminAccount,
  ListAdminAccountsRequest,
  UpsertAdminAccountRequest,
} from '@/generated/proto/admin/v1/admin';
import { adminClient } from '@/lib/api';
import type * as React from 'react';
import { useCallback, useEffect, useState } from 'react';

const ROLE_OPTIONS: readonly AdminRoleCode[] = ['super_admin', 'operator', 'analyst'];

function toRoleCode(role: string): AdminRoleCode {
  if (role === 'super_admin' || role === 'operator' || role === 'analyst') {
    return role;
  }
  return 'analyst';
}

export default function AccountsPage() {
  const session = useAdminSession();
  const [accounts, setAccounts] = useState<readonly AdminAccount[]>([]);
  const [username, setUsername] = useState('');
  const [displayName, setDisplayName] = useState('');
  const [password, setPassword] = useState('');
  const [role, setRole] = useState<AdminRoleCode>('analyst');
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState('');

  const loadAccounts = useCallback(async (): Promise<void> => {
    setLoading(true);
    setErrorMsg('');
    try {
      const reply = await adminClient.listAdminAccounts(
        ListAdminAccountsRequest.create({ pageSize: 50, pageOffset: 0 }),
      );
      setAccounts(reply.items);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '加载账号列表失败');
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadAccounts();
  }, [loadAccounts]);

  async function handleUpsertAccount(event: React.FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    const cleanUser = username.trim().toLowerCase();
    if (cleanUser.length < 3 || displayName.trim().length === 0) {
      setErrorMsg('请输入登录名（至少 3 位）和昵称。');
      return;
    }
    setErrorMsg('');
    try {
      await adminClient.upsertAdminAccount(
        UpsertAdminAccountRequest.create({
          username: cleanUser,
          displayName: displayName.trim(),
          password,
          role,
          enabled: true,
        }),
      );
      setUsername('');
      setDisplayName('');
      setPassword('');
      await loadAccounts();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '保存账号失败');
    }
  }

  async function toggleEnabled(acc: AdminAccount): Promise<void> {
    try {
      await adminClient.upsertAdminAccount(
        UpsertAdminAccountRequest.create({
          username: acc.username,
          displayName: acc.displayName,
          password: '',
          role: acc.role,
          enabled: !acc.enabled,
        }),
      );
      await loadAccounts();
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '更新状态失败');
    }
  }

  return (
    <PermissionGate permission="rbac:manage" pageLabel="账号与权限">
      <div className="space-y-6">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">账号与权限管理</h1>
          <p className="text-sm text-neutral-500">
            添加管理员或普通用户，并按角色分配不同页面访问权限（实时读写 admin.db）
          </p>
        </div>

        <div className="grid gap-4 md:grid-cols-3">
          {ROLE_OPTIONS.map((code) => {
            const preset = ROLE_PRESETS[code];
            return (
              <Card key={code}>
                <CardHeader className="pb-2">
                  <CardTitle>{preset.label}</CardTitle>
                  <CardDescription>{preset.description}</CardDescription>
                </CardHeader>
                <CardContent className="flex flex-wrap gap-1.5">
                  {preset.allowedPages.map((page) => (
                    <Badge key={`${code}-${page}`} variant="secondary">
                      {page}
                    </Badge>
                  ))}
                </CardContent>
              </Card>
            );
          })}
        </div>

        <Card>
          <CardHeader>
            <CardTitle>新增 / 更新账号</CardTitle>
            <CardDescription>支持创建超级管理员、运营/招聘管理员、普通只读用户</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleUpsertAccount} className="grid gap-3 md:grid-cols-5">
              <Input
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="登录名（>=3位）"
              />
              <Input
                value={displayName}
                onChange={(e) => setDisplayName(e.target.value)}
                placeholder="姓名 / 昵称"
              />
              <Input
                type="password"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                placeholder="初始密码（可选）"
              />
              <select
                value={role}
                onChange={(e) => setRole(e.target.value as AdminRoleCode)}
                className="flex h-9 w-full rounded-md border border-neutral-200 bg-white px-3 py-1 text-sm text-neutral-900 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-neutral-900"
              >
                {ROLE_OPTIONS.map((code) => (
                  <option key={code} value={code}>
                    {ROLE_PRESETS[code].label}
                  </option>
                ))}
              </select>
              <Button type="submit">保存账号</Button>
            </form>
            {errorMsg.length > 0 ? <p className="mt-2 text-xs text-red-600">{errorMsg}</p> : null}
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>已注册账号（{accounts.length}）</CardTitle>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>登录名</TableHead>
                  <TableHead>昵称</TableHead>
                  <TableHead>角色</TableHead>
                  <TableHead>可访问页面</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead>操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading ? (
                  <TableRow>
                    <TableCell colSpan={6} className="text-center text-neutral-500">
                      加载中...
                    </TableCell>
                  </TableRow>
                ) : (
                  accounts.map((acc) => {
                    const preset = ROLE_PRESETS[toRoleCode(acc.role)];
                    return (
                      <TableRow key={acc.adminId}>
                        <TableCell className="font-mono text-xs">{acc.username}</TableCell>
                        <TableCell className="font-medium">{acc.displayName}</TableCell>
                        <TableCell>
                          <Badge variant={acc.role === 'super_admin' ? 'default' : 'outline'}>
                            {preset.label}
                          </Badge>
                        </TableCell>
                        <TableCell className="text-xs text-neutral-600">
                          {preset.allowedPages.join('、')}
                        </TableCell>
                        <TableCell>
                          <Badge variant={acc.enabled ? 'success' : 'outline'}>
                            {acc.enabled ? '启用' : '停用'}
                          </Badge>
                        </TableCell>
                        <TableCell>
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={acc.username === session.username}
                            onClick={() => void toggleEnabled(acc)}
                          >
                            {acc.enabled ? '停用' : '启用'}
                          </Button>
                        </TableCell>
                      </TableRow>
                    );
                  })
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </PermissionGate>
  );
}
