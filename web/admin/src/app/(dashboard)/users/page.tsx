'use client';

import { PermissionGate } from '@/components/permission-gate';
import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import { AdminListUsersRequest, type AdminUserSummary } from '@/generated/proto/skill/v1/skill';
import { adminClient } from '@/lib/api';
import Link from 'next/link';
import { useEffect, useState } from 'react';

export default function UsersPage() {
  const [users, setUsers] = useState<readonly AdminUserSummary[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    let cancelled = false;
    adminClient
      .listUsers(AdminListUsersRequest.create({ pageSize: 50, pageOffset: 0 }))
      .then((res) => {
        if (!cancelled) {
          setUsers(res.items);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setErrorMsg(err instanceof Error ? err.message : '加载用户失败');
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false);
        }
      });
    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <PermissionGate permission="user:read" pageLabel="用户画像">
      <div className="space-y-6">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">用户画像</h1>
          <p className="text-sm text-neutral-500">
            仅展示脱敏技能关键词与统计分布，查询画像会记录审计日志
          </p>
        </div>
        <Card>
          <CardHeader>
            <CardTitle>用户列表（{users.length}）</CardTitle>
            <CardDescription>
              点击用户 ID 查看能力画像、来源占比与主动/实操/模型区分
            </CardDescription>
          </CardHeader>
          <CardContent>
            {errorMsg.length > 0 ? <p className="mb-3 text-xs text-red-600">{errorMsg}</p> : null}
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>User ID</TableHead>
                  <TableHead>邮箱</TableHead>
                  <TableHead>技能数</TableHead>
                  <TableHead>活跃 Agent</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading ? (
                  <TableRow>
                    <TableCell colSpan={4} className="text-center text-neutral-500">
                      加载中...
                    </TableCell>
                  </TableRow>
                ) : users.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={4} className="text-center text-neutral-500">
                      暂无注册用户
                    </TableCell>
                  </TableRow>
                ) : (
                  users.map((user) => (
                    <TableRow key={user.userId}>
                      <TableCell>
                        <Link
                          href={`/users/detail?id=${encodeURIComponent(user.userId)}`}
                          className="font-medium text-neutral-900 underline underline-offset-4 hover:text-neutral-600"
                        >
                          {user.userId}
                        </Link>
                      </TableCell>
                      <TableCell>{user.isGuest ? '匿名设备' : user.email}</TableCell>
                      <TableCell>{user.skillCount}</TableCell>
                      <TableCell>
                        <div className="flex flex-wrap gap-1">
                          {user.activeAgents.map((agent) => (
                            <Badge key={`${user.userId}-${agent}`} variant="outline">
                              {agent}
                            </Badge>
                          ))}
                        </div>
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>
      </div>
    </PermissionGate>
  );
}
