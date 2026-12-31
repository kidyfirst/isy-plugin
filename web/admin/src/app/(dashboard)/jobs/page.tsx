'use client';

import { useAdminSession } from '@/components/admin-session-provider';
import { AutoPushProgressDialog } from '@/components/auto-push-progress-dialog';
import { BatchPushDialog } from '@/components/batch-push-dialog';
import { PermissionGate } from '@/components/permission-gate';
import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { RowActionsMenu } from '@/components/ui/dropdown-menu';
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
  AdminCreateJobRequest,
  AdminListJobsRequest,
  type JobItem,
} from '@/generated/proto/job/v1/job';
import {
  AdminAckAutoPushTaskRequest,
  AdminGetAutoPushTaskRequest,
  AdminStartAutoPushJobRequest,
  type AutoPushTaskStatus,
} from '@/generated/proto/push/v1/push';
import { adminClient } from '@/lib/api';
import { hasPermission } from '@/lib/auth';
import { AlertCircle, History, Send, Sparkles, X } from 'lucide-react';
import type * as React from 'react';
import { useCallback, useEffect, useState } from 'react';

export default function JobsPage() {
  const session = useAdminSession();
  const [jobs, setJobs] = useState<readonly JobItem[]>([]);
  const [query, setQuery] = useState('');
  const [title, setTitle] = useState('');
  const [company, setCompany] = useState('');
  const [tagsText, setTagsText] = useState('');
  const [loading, setLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');
  const [pushJob, setPushJob] = useState<JobItem | null>(null);
  const [autoTask, setAutoTask] = useState<AutoPushTaskStatus | null>(null);
  const [autoError, setAutoError] = useState('');
  const [ackingAutoTask, setAckingAutoTask] = useState(false);
  const [toastMsg, setToastMsg] = useState('');
  const canWrite = hasPermission(session.permissions, 'job:write');
  const hasActiveAutoTask = autoTask !== null && autoTask.hasTask;

  const showToast = useCallback((message: string): void => {
    setToastMsg(message);
  }, []);

  useEffect(() => {
    if (toastMsg.length === 0) {
      return;
    }
    const timer = window.setTimeout(() => {
      setToastMsg('');
    }, 4500);
    return () => {
      window.clearTimeout(timer);
    };
  }, [toastMsg]);

  const loadJobs = useCallback(async (searchQuery: string): Promise<void> => {
    setLoading(true);
    setErrorMsg('');
    try {
      const reply = await adminClient.listJobs(
        AdminListJobsRequest.create({
          query: searchQuery,
          pageSize: 50,
          pageOffset: 0,
        }),
      );
      setJobs(reply.items);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '加载职位失败');
    } finally {
      setLoading(false);
    }
  }, []);

  const loadAutoPushTask = useCallback(async (): Promise<void> => {
    try {
      const status = await adminClient.getAutoPushTask(AdminGetAutoPushTaskRequest.create({}));
      if (status.hasTask) {
        setAutoTask(status);
      } else {
        setAutoTask(null);
      }
    } catch {
      // Ignore silent status check failures on initial mount.
    }
  }, []);

  useEffect(() => {
    if (!session.authenticated) {
      return;
    }
    void loadJobs('');
    void loadAutoPushTask();
  }, [session.authenticated, loadJobs, loadAutoPushTask]);

  // Poll while an auto-push task is matching or pushing.
  useEffect(() => {
    if (
      !session.authenticated ||
      autoTask === null ||
      !autoTask.hasTask ||
      (autoTask.status !== 'matching' && autoTask.status !== 'pushing')
    ) {
      return;
    }
    const timer = window.setInterval(() => {
      void loadAutoPushTask();
    }, 500);
    return () => {
      window.clearInterval(timer);
    };
  }, [session.authenticated, autoTask, loadAutoPushTask]);

  async function handleStartAutoPush(job: JobItem): Promise<void> {
    setErrorMsg('');
    setAutoError('');
    try {
      const status = await adminClient.startAutoPushJob(
        AdminStartAutoPushJobRequest.create({
          jobId: job.jobId,
          minScore: 90,
          operatorName: '',
        }),
      );
      setAutoTask(status);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : '启动自动推送失败';
      showToast(msg);
      setErrorMsg(msg);
      void loadAutoPushTask();
    }
  }

  async function handleAckAutoPush(): Promise<void> {
    if (autoTask === null) {
      return;
    }
    setAckingAutoTask(true);
    setAutoError('');
    try {
      await adminClient.ackAutoPushTask(
        AdminAckAutoPushTaskRequest.create({ taskId: autoTask.taskId }),
      );
      setAutoTask(null);
    } catch (err: unknown) {
      setAutoError(err instanceof Error ? err.message : '确认关闭任务失败');
    } finally {
      setAckingAutoTask(false);
    }
  }

  async function handleCreateJob(event: React.FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    if (title.trim().length === 0 || company.trim().length === 0) {
      return;
    }
    const tags = tagsText
      .split(',')
      .map((t) => t.trim().toLowerCase())
      .filter((t) => t.length > 0);
    setErrorMsg('');
    try {
      await adminClient.createJob(
        AdminCreateJobRequest.create({
          title: title.trim(),
          company: company.trim(),
          city: '远程',
          remote: true,
          tags,
          source: 'manual',
          status: 'published',
        }),
      );
      setTitle('');
      setCompany('');
      setTagsText('');
      await loadJobs(query);
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '录入职位失败');
    }
  }

  function handlePushConflict(message: string): void {
    showToast(message);
    void loadAutoPushTask();
  }

  async function handleOpenManualPush(job: JobItem): Promise<void> {
    setErrorMsg('');
    try {
      const status = await adminClient.getAutoPushTask(AdminGetAutoPushTaskRequest.create({}));
      if (status.hasTask) {
        setAutoTask(status);
        const op = status.operatorName.length > 0 ? status.operatorName : '其他管理员';
        const tip =
          status.status === 'completed'
            ? `${op} 刚刚完成了「${status.jobTitle}」的推送（共 ${status.matchedUsers} 位用户），请先确认后再推送其他职位`
            : status.matchedUsers > 0
              ? `${op} 正在推送该职位「${status.jobTitle}」给 ${status.matchedUsers} 位用户`
              : `${op} 正在匹配并推送「${status.jobTitle}」`;
        showToast(tip);
        return;
      }
    } catch {
      // Fallback to opening dialog; backend StartManualPushJob still enforces the lock.
    }
    setPushJob(job);
  }

  return (
    <PermissionGate permission="job:read" pageLabel="职位管理">
      <div className="space-y-6">
        {toastMsg.length > 0 ? (
          <div
            role="status"
            aria-live="polite"
            className="fixed right-6 top-6 z-[80] flex max-w-md items-start gap-2.5 rounded-lg border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-900 shadow-lg"
          >
            <AlertCircle className="mt-0.5 h-4 w-4 shrink-0 text-amber-600" />
            <span className="flex-1">{toastMsg}</span>
            <button
              type="button"
              onClick={() => setToastMsg('')}
              className="rounded p-0.5 text-amber-500 hover:bg-amber-100 hover:text-amber-800"
              aria-label="关闭提示"
            >
              <X className="h-4 w-4" />
            </button>
          </div>
        ) : null}

        <div>
          <h1 className="text-xl font-semibold tracking-tight">职位管理</h1>
          <p className="text-sm text-neutral-500">
            录入、检索、上下架职位及手动批量推送（实时调用 AdminServiceHttpClient）
          </p>
        </div>

        <Card>
          <CardHeader>
            <CardTitle>快速录入职位</CardTitle>
            <CardDescription>标签用逗号分隔，提交后调用 POST /v1/admin/jobs/create</CardDescription>
          </CardHeader>
          <CardContent>
            <form onSubmit={handleCreateJob} className="grid gap-3 md:grid-cols-4">
              <Input
                value={title}
                onChange={(e) => setTitle(e.target.value)}
                placeholder="职位名称"
              />
              <Input
                value={company}
                onChange={(e) => setCompany(e.target.value)}
                placeholder="公司名称"
              />
              <Input
                value={tagsText}
                onChange={(e) => setTagsText(e.target.value)}
                placeholder="go, kratos, grpc"
              />
              <Button type="submit">录入职位</Button>
            </form>
            {errorMsg.length > 0 ? <p className="mt-2 text-xs text-red-600">{errorMsg}</p> : null}
          </CardContent>
        </Card>

        <Card>
          <CardHeader className="flex flex-row items-center justify-between space-y-0">
            <CardTitle>职位列表（{jobs.length}）</CardTitle>
            <div className="flex gap-2">
              <Input
                className="max-w-xs"
                value={query}
                onChange={(e) => setQuery(e.target.value)}
                placeholder="搜索标题或公司..."
              />
              <Button variant="outline" onClick={() => void loadJobs(query)}>
                查询
              </Button>
            </div>
          </CardHeader>
          <CardContent>
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>职位</TableHead>
                  <TableHead>公司</TableHead>
                  <TableHead>城市 / 远程</TableHead>
                  <TableHead>技能标签</TableHead>
                  <TableHead>状态</TableHead>
                  <TableHead className="text-right">操作</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {loading ? (
                  <TableRow>
                    <TableCell colSpan={6} className="text-center text-neutral-500">
                      加载中...
                    </TableCell>
                  </TableRow>
                ) : jobs.length === 0 ? (
                  <TableRow>
                    <TableCell colSpan={6} className="text-center text-neutral-500">
                      暂无职位数据
                    </TableCell>
                  </TableRow>
                ) : (
                  jobs.map((job) => (
                    <TableRow key={job.jobId}>
                      <TableCell className="font-medium">{job.title}</TableCell>
                      <TableCell>{job.company}</TableCell>
                      <TableCell>{job.remote ? `${job.city} / 远程` : job.city}</TableCell>
                      <TableCell>
                        <div className="flex flex-wrap gap-1">
                          {job.tags.map((tag) => (
                            <Badge key={`${job.jobId}-${tag}`} variant="secondary">
                              {tag}
                            </Badge>
                          ))}
                        </div>
                      </TableCell>
                      <TableCell>
                        <Badge variant={job.status === 'published' ? 'success' : 'outline'}>
                          {job.status}
                        </Badge>
                      </TableCell>
                      <TableCell className="text-right">
                        <div className="flex justify-end gap-2">
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={!canWrite || hasActiveAutoTask}
                            onClick={() => void handleStartAutoPush(job)}
                          >
                            <Sparkles className="mr-1 h-3.5 w-3.5" />
                            自动推送
                          </Button>
                          <Button
                            type="button"
                            variant="outline"
                            size="sm"
                            disabled={!canWrite || hasActiveAutoTask}
                            onClick={() => {
                              void handleOpenManualPush(job);
                            }}
                          >
                            <Send className="mr-1 h-3.5 w-3.5" />
                            推送给批量用户
                          </Button>
                          <RowActionsMenu
                            items={[
                              {
                                key: 'push-history',
                                label: '推送记录',
                                icon: <History className="h-3.5 w-3.5" />,
                                href: `/jobs/push-history?jobId=${encodeURIComponent(job.jobId)}&title=${encodeURIComponent(job.title)}`,
                              },
                            ]}
                          />
                        </div>
                      </TableCell>
                    </TableRow>
                  ))
                )}
              </TableBody>
            </Table>
          </CardContent>
        </Card>

        <BatchPushDialog
          job={pushJob}
          open={pushJob !== null}
          onClose={() => setPushJob(null)}
          onTaskStarted={(task) => setAutoTask(task)}
          onConflict={handlePushConflict}
        />

        <AutoPushProgressDialog
          task={autoTask}
          acking={ackingAutoTask}
          errorMsg={autoError}
          onAck={() => void handleAckAutoPush()}
        />
      </div>
    </PermissionGate>
  );
}
