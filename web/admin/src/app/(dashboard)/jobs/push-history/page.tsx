'use client';

import { useAdminSession } from '@/components/admin-session-provider';
import { PermissionGate } from '@/components/permission-gate';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import {
  AdminListJobPushBatchesRequest,
  type JobPushBatchItem,
} from '@/generated/proto/push/v1/push';
import { adminClient } from '@/lib/api';
import { ArrowLeft, RefreshCw } from 'lucide-react';
import Link from 'next/link';
import { useSearchParams } from 'next/navigation';
import { Suspense, useCallback, useEffect, useState } from 'react';

function formatTimestamp(ts: JobPushBatchItem['startedAt']): string {
  if (ts === undefined) {
    return '—';
  }
  const ms = Number(ts.seconds) * 1000 + Math.floor(ts.nanos / 1_000_000);
  if (!Number.isFinite(ms) || ms <= 0) {
    return '—';
  }
  return new Date(ms).toLocaleString('zh-CN', { hour12: false });
}

function PushHistoryContent() {
  const session = useAdminSession();
  const searchParams = useSearchParams();
  const jobId = searchParams.get('jobId') ?? '';
  const jobTitle = searchParams.get('title') ?? jobId;

  const [items, setItems] = useState<readonly JobPushBatchItem[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  const loadBatches = useCallback(async (): Promise<void> => {
    if (jobId.length === 0) {
      return;
    }
    setLoading(true);
    setErrorMsg('');
    try {
      const reply = await adminClient.listJobPushBatches(
        AdminListJobPushBatchesRequest.create({
          jobId,
          pageSize: 50,
          pageOffset: 0,
        }),
      );
      setItems(reply.items);
      setTotal(reply.total);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '加载推送记录失败');
    } finally {
      setLoading(false);
    }
  }, [jobId]);

  useEffect(() => {
    if (!session.authenticated || jobId.length === 0) {
      return;
    }
    void loadBatches();
  }, [session.authenticated, jobId, loadBatches]);

  const totalTargetUsers = items.reduce((acc, it) => acc + it.targetUsers, 0);
  const totalSuccessUsers = items.reduce((acc, it) => acc + it.successUsers, 0);
  const totalOpenedUsers = items.reduce((acc, it) => acc + it.openedUsers, 0);
  const overallOpenRate =
    totalTargetUsers > 0 ? Math.round((totalOpenedUsers / totalTargetUsers) * 10000) / 100 : 0;

  return (
    <PermissionGate permission="job:read" pageLabel="推送记录">
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="space-y-1">
            <Link
              href="/jobs"
              className="inline-flex items-center gap-1 text-xs text-neutral-500 hover:text-neutral-900"
            >
              <ArrowLeft className="h-3.5 w-3.5" />
              返回职位管理
            </Link>
            <h1 className="text-xl font-semibold tracking-tight">推送记录 · {jobTitle}</h1>
            <p className="text-xs text-neutral-500">职位 ID：{jobId || '未指定'}</p>
          </div>
          <Button variant="outline" size="sm" onClick={() => void loadBatches()} disabled={loading}>
            <RefreshCw className={`mr-1.5 h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        </div>

        <div className="grid gap-4 md:grid-cols-4">
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>推送批次</CardDescription>
              <CardTitle className="text-2xl">{total}</CardTitle>
            </CardHeader>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>累计推送用户数</CardDescription>
              <CardTitle className="text-2xl">{totalTargetUsers}</CardTitle>
            </CardHeader>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>累计推送成功数</CardDescription>
              <CardTitle className="text-2xl">{totalSuccessUsers}</CardTitle>
            </CardHeader>
          </Card>
          <Card>
            <CardHeader className="pb-2">
              <CardDescription>打开职位详情用户数 / 打开率</CardDescription>
              <CardTitle className="text-2xl">
                {totalOpenedUsers}
                <span className="ml-2 text-sm font-normal text-neutral-500">
                  （{overallOpenRate}%）
                </span>
              </CardTitle>
            </CardHeader>
          </Card>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>批次明细</CardTitle>
            <CardDescription>每次自动/手动推送的用户数、成功数与去重后的详情页打开数</CardDescription>
          </CardHeader>
          <CardContent>
            {errorMsg.length > 0 ? (
              <p className="mb-3 text-sm text-red-600">{errorMsg}</p>
            ) : null}
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>推送时间</TableHead>
                  <TableHead>方式</TableHead>
                  <TableHead>发起人</TableHead>
                  <TableHead>筛选条件</TableHead>
                  <TableHead>推送用户数</TableHead>
                  <TableHead>推送成功数</TableHead>
                  <TableHead>打开用户数</TableHead>
                  <TableHead>渠道</TableHead>
                  <TableHead>状态</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {jobId.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={9} className="text-center text-neutral-500">
                      缺少 jobId 参数，请从职位列表点击「推送记录」进入
                    </TableCell>
                  </TableRow>
                ) : loading ? (
                  <TableRow>
                    <TableCell colSpan={9} className="text-center text-neutral-500">
                      加载中...
                    </TableCell>
                  </TableRow>
                ) : items.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={9} className="text-center text-neutral-500">
                      暂无推送记录
                    </TableCell>
                  </TableRow>
                ) : (
                  items.map((item) => (
                    <TableRow key={item.batchId}>
                      <TableCell className="whitespace-nowrap text-xs text-neutral-600">
                        {formatTimestamp(item.startedAt)}
                      </TableCell>
                      <TableCell>
                        <Badge variant={item.mode === 'auto' ? 'secondary' : 'outline'}>
                          {item.mode === 'auto' ? '自动推送' : '手动批量'}
                        </Badge>
                      </TableCell>
                      <TableCell>{item.operatorName || '—'}</TableCell>
                      <TableCell className="max-w-[200px] truncate text-xs text-neutral-600">
                        {item.filterSummary || '—'}
                      </TableCell>
                      <TableCell className="font-medium">{item.targetUsers}</TableCell>
                      <TableCell className="font-medium text-emerald-700">
                        {item.successUsers}
                      </TableCell>
                      <TableCell className="font-medium">
                        {item.openedUsers}
                        <span className="ml-1 text-xs font-normal text-neutral-500">
                          （{item.openRate}%）
                        </span>
                      </TableCell>
                      <TableCell className="text-xs text-neutral-500">
                        {item.channels.join(', ') || '—'}
                      </TableCell>
                      <TableCell>
                        <Badge variant={item.status === 'completed' ? 'success' : 'outline'}>
                          {item.status === 'completed'
                            ? '已完成'
                            : item.status === 'failed'
                              ? '失败'
                              : '进行中'}
                        </Badge>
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

export default function PushHistoryPage() {
  return (
    <Suspense
      fallback={<div className="py-10 text-center text-sm text-neutral-500">加载中...</div>}
    >
      <PushHistoryContent />
    </Suspense>
  );
}
