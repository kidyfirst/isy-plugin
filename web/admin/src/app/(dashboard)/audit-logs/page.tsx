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
import { type AuditLogItem, ListAuditLogsRequest } from '@/generated/proto/admin/v1/admin';
import { adminClient } from '@/lib/api';
import { useEffect, useState } from 'react';

export default function AuditLogsPage() {
  const [logs, setLogs] = useState<readonly AuditLogItem[]>([]);
  const [loading, setLoading] = useState(true);
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    let cancelled = false;
    adminClient
      .listAuditLogs(ListAuditLogsRequest.create({ pageSize: 50, pageOffset: 0 }))
      .then((reply) => {
        if (!cancelled) {
          setLogs(reply.items);
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          setErrorMsg(err instanceof Error ? err.message : '加载审计日志失败');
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
    <PermissionGate permission="audit:read" pageLabel="审计日志">
      <div className="space-y-6">
        <div>
          <h1 className="text-xl font-semibold tracking-tight">审计日志</h1>
          <p className="text-sm text-neutral-500">
            追踪全部职位写操作、Agent 注册变更与用户画像访问记录（实时读取 admin.db）
          </p>
        </div>
        <Card>
          <CardHeader>
            <CardTitle>操作流水（{logs.length}）</CardTitle>
            <CardDescription>需具备 audit:read 权限（默认 super_admin）</CardDescription>
          </CardHeader>
          <CardContent>
            {errorMsg.length > 0 ? <p className="mb-3 text-xs text-red-600">{errorMsg}</p> : null}
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>ID</TableHead>
                  <TableHead>管理员</TableHead>
                  <TableHead>动作</TableHead>
                  <TableHead>目标 ID</TableHead>
                  <TableHead>摘要</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading ? (
                  <TableRow>
                    <TableCell colSpan={5} className="text-center text-neutral-500">
                      加载中...
                    </TableCell>
                  </TableRow>
                ) : logs.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={5} className="text-center text-neutral-500">
                      暂无审计记录
                    </TableCell>
                  </TableRow>
                ) : (
                  logs.map((log) => (
                    <TableRow key={log.id}>
                      <TableCell>{log.id}</TableCell>
                      <TableCell className="font-medium">{log.username}</TableCell>
                      <TableCell>
                        <Badge variant="outline">{log.action}</Badge>
                      </TableCell>
                      <TableCell className="font-mono text-xs">{log.targetId}</TableCell>
                      <TableCell>{log.summary}</TableCell>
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
