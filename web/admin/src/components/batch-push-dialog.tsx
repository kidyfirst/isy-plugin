'use client';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import { Select } from '@/components/ui/select';
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '@/components/ui/table';
import type { JobItem } from '@/generated/proto/job/v1/job';
import {
  AdminBatchPushJobRequest,
  type AutoPushTaskStatus,
  SkillTierFilter,
} from '@/generated/proto/push/v1/push';
import {
  AdminFilterUsersBySkillsRequest,
  AdminListExistingSkillsRequest,
  type ExistingSkillOption,
  type FilteredUserItem,
  SkillLevelFilter,
} from '@/generated/proto/skill/v1/skill';
import { adminClient } from '@/lib/api';
import { Plus, Send, Trash2, X } from 'lucide-react';
import { useCallback, useEffect, useState } from 'react';

type SkillTierLevel = 'top10' | 'top50' | 'low';

interface FilterRule {
  readonly keyword: string;
  readonly level: SkillTierLevel;
}

const LEVEL_OPTIONS: readonly { readonly value: SkillTierLevel; readonly label: string }[] = [
  { value: 'top10', label: 'Top 10%（高频）' },
  { value: 'top50', label: 'Top 50%（中高频）' },
  { value: 'low', label: 'Low（低频 / 后50%）' },
];

const LEVEL_LABELS: Readonly<Record<string, string>> = {
  top10: 'Top 10%',
  top50: 'Top 50%',
  low: 'Low',
};

const PAGE_SIZE = 5;

export interface BatchPushDialogProps {
  readonly job: JobItem | null;
  readonly open: boolean;
  readonly onClose: () => void;
  readonly onTaskStarted: (task: AutoPushTaskStatus) => void;
  readonly onConflict: (message: string) => void;
}

export function BatchPushDialog({
  job,
  open,
  onClose,
  onTaskStarted,
  onConflict,
}: BatchPushDialogProps) {
  const [skillOptions, setSkillOptions] = useState<readonly ExistingSkillOption[]>([]);
  const [loadingSkills, setLoadingSkills] = useState(false);
  const [selectedKeyword, setSelectedKeyword] = useState('');
  const [selectedLevel, setSelectedLevel] = useState<SkillTierLevel>('top10');
  const [rules, setRules] = useState<readonly FilterRule[]>([]);

  const [users, setUsers] = useState<readonly FilteredUserItem[]>([]);
  const [totalUsers, setTotalUsers] = useState(0);
  const [page, setPage] = useState(0);
  const [loadingUsers, setLoadingUsers] = useState(false);

  const [confirmOpen, setConfirmOpen] = useState(false);
  const [pushing, setPushing] = useState(false);
  const [errorMsg, setErrorMsg] = useState('');

  const loadSkills = useCallback(async (): Promise<void> => {
    setLoadingSkills(true);
    setErrorMsg('');
    try {
      const reply = await adminClient.listExistingSkills(
        AdminListExistingSkillsRequest.create({ query: '' }),
      );
      setSkillOptions(reply.items);
      const first = reply.items[0];
      if (first !== undefined) {
        setSelectedKeyword((prev) => (prev.length > 0 ? prev : first.keyword));
      }
    } catch (err: unknown) {
      setErrorMsg(err instanceof Error ? err.message : '加载已有技能列表失败');
    } finally {
      setLoadingSkills(false);
    }
  }, []);

  const loadFilteredUsers = useCallback(
    async (activeRules: readonly FilterRule[], pageIndex: number): Promise<void> => {
      setLoadingUsers(true);
      setErrorMsg('');
      try {
        const reply = await adminClient.filterUsersBySkills(
          AdminFilterUsersBySkillsRequest.create({
            filters: activeRules.map((r) =>
              SkillLevelFilter.create({ keyword: r.keyword, level: r.level }),
            ),
            pageSize: PAGE_SIZE,
            pageOffset: pageIndex * PAGE_SIZE,
          }),
        );
        setUsers(reply.items);
        setTotalUsers(reply.total);
      } catch (err: unknown) {
        setErrorMsg(err instanceof Error ? err.message : '筛选用户失败');
      } finally {
        setLoadingUsers(false);
      }
    },
    [],
  );

  // Reset state whenever the dialog opens for a job.
  useEffect(() => {
    if (!open || job === null) {
      return;
    }
    setRules([]);
    setPage(0);
    setConfirmOpen(false);
    setErrorMsg('');
    setSelectedLevel('top10');
    void loadSkills();
    void loadFilteredUsers([], 0);
  }, [open, job, loadSkills, loadFilteredUsers]);

  // Re-query when rules or page change while open.
  useEffect(() => {
    if (!open || job === null) {
      return;
    }
    void loadFilteredUsers(rules, page);
  }, [open, job, rules, page, loadFilteredUsers]);

  if (!open || job === null) {
    return null;
  }

  const activeJob = job;
  const totalPages = Math.max(1, Math.ceil(totalUsers / PAGE_SIZE));

  function handleAddRule(): void {
    const keyword = selectedKeyword.trim().toLowerCase();
    if (keyword.length === 0) {
      return;
    }
    setPage(0);
    setRules((prev) => {
      const idx = prev.findIndex((r) => r.keyword === keyword);
      if (idx >= 0) {
        return prev.map((r, i) => (i === idx ? { keyword, level: selectedLevel } : r));
      }
      return [...prev, { keyword, level: selectedLevel }];
    });
  }

  function handleRemoveRule(keyword: string): void {
    setPage(0);
    setRules((prev) => prev.filter((r) => r.keyword !== keyword));
  }

  function handleClearRules(): void {
    setPage(0);
    setRules([]);
  }

  async function handleConfirmPush(): Promise<void> {
    setPushing(true);
    setErrorMsg('');
    try {
      const reply = await adminClient.batchPushJob(
        AdminBatchPushJobRequest.create({
          jobId: activeJob.jobId,
          filters: rules.map((r) =>
            SkillTierFilter.create({ keyword: r.keyword, level: r.level }),
          ),
          userIds: [],
          operatorName: '',
        }),
      );
      setConfirmOpen(false);
      onClose();
      if (reply.task !== undefined) {
        onTaskStarted(reply.task);
      }
    } catch (err: unknown) {
      setConfirmOpen(false);
      const msg = err instanceof Error ? err.message : '批量推送失败';
      if (msg.includes('正在推送') || msg.includes('正在匹配') || msg.includes('确认')) {
        onClose();
        onConflict(msg);
      } else {
        setErrorMsg(msg);
      }
    } finally {
      setPushing(false);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
      role="dialog"
      aria-modal="true"
      aria-label="筛选并批量推送职位"
    >
      <div className="flex max-h-[90vh] w-full max-w-4xl flex-col overflow-hidden rounded-xl border border-neutral-200 bg-white shadow-xl">
        {/* Header */}
        <div className="flex items-start justify-between border-b border-neutral-200 px-6 py-4">
          <div>
            <h2 className="text-lg font-semibold text-neutral-900">批量推送职位</h2>
            <p className="mt-0.5 text-sm text-neutral-500">
              目标职位：
              <span className="font-medium text-neutral-800">{activeJob.title}</span>
              {' · '}
              {activeJob.company}
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            className="rounded-md p-1 text-neutral-400 hover:bg-neutral-100 hover:text-neutral-700"
            aria-label="关闭弹框"
          >
            <X className="h-5 w-5" />
          </button>
        </div>

        {/* Body */}
        <div className="flex-1 space-y-4 overflow-y-auto px-6 py-4">
          {/* Filter Builder */}
          <div className="rounded-lg border border-neutral-200 bg-neutral-50 p-4">
            <div className="mb-2 flex items-center justify-between">
              <span className="text-sm font-medium text-neutral-800">
                添加技能筛选条件（从用户画像已有技能中选择）
              </span>
              {rules.length > 0 ? (
                <button
                  type="button"
                  onClick={handleClearRules}
                  className="inline-flex items-center gap-1 text-xs text-neutral-500 hover:text-red-600"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                  清空规则
                </button>
              ) : null}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <Select
                className="min-w-[230px]"
                value={selectedKeyword}
                onValueChange={(next) => setSelectedKeyword(next)}
                disabled={loadingSkills || skillOptions.length === 0}
                placeholder={loadingSkills ? '加载技能中...' : '暂无用户技能数据'}
                options={skillOptions.map((opt) => ({
                  value: opt.keyword,
                  label: opt.keyword,
                  hint: `${opt.userCount}人 / ${opt.totalHits}次`,
                }))}
              />

              <Select
                className="min-w-[190px]"
                value={selectedLevel}
                onValueChange={(next) => setSelectedLevel(next as SkillTierLevel)}
                options={LEVEL_OPTIONS.map((opt) => ({
                  value: opt.value,
                  label: opt.label,
                }))}
              />

              <Button
                type="button"
                variant="outline"
                onClick={handleAddRule}
                disabled={selectedKeyword.length === 0}
              >
                <Plus className="mr-1 h-4 w-4" />
                添加筛选
              </Button>
            </div>

            <p className="mt-2 text-xs text-neutral-500">
              多条规则之间为「且」关系（需同时满足），同一技能重复添加会更新其级别；不添加规则时默认筛选全部用户。
            </p>

            {rules.length > 0 ? (
              <div className="mt-3 flex flex-wrap gap-2">
                {rules.map((rule) => (
                  <span
                    key={rule.keyword}
                    className="inline-flex items-center gap-1.5 rounded-full border border-neutral-300 bg-white px-3 py-1 text-xs font-medium text-neutral-800"
                  >
                    <span>{rule.keyword}</span>
                    <Badge variant="secondary">{LEVEL_LABELS[rule.level] ?? rule.level}</Badge>
                    <button
                      type="button"
                      onClick={() => handleRemoveRule(rule.keyword)}
                      className="ml-0.5 text-neutral-400 hover:text-red-600"
                      aria-label={`移除 ${rule.keyword}`}
                    >
                      <X className="h-3.5 w-3.5" />
                    </button>
                  </span>
                ))}
              </div>
            ) : null}
          </div>

          {errorMsg.length > 0 ? (
            <div className="rounded-md border border-red-200 bg-red-50 px-3 py-2 text-sm text-red-700">
              {errorMsg}
            </div>
          ) : null}

          {/* Filtered Users Preview */}
          <div className="space-y-2">
            <div className="flex items-center justify-between">
              <div className="text-sm font-medium text-neutral-900">
                匹配用户列表
                <span className="ml-2 text-neutral-500">共 {totalUsers} 位用户</span>
              </div>
              <span className="text-xs text-neutral-500">
                第 {totalUsers === 0 ? 0 : page + 1} / {totalUsers === 0 ? 0 : totalPages} 页
              </span>
            </div>

            <div className="rounded-lg border border-neutral-200">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>用户</TableHead>
                    <TableHead>技能数</TableHead>
                    <TableHead>命中筛选技能（次数 / 排名）</TableHead>
                    <TableHead>活跃 Agent</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {loadingUsers ? (
                    <TableRow>
                      <TableCell colSpan={4} className="text-center text-neutral-500">
                        筛选中...
                      </TableCell>
                    </TableRow>
                  ) : users.length === 0 ? (
                    <TableRow>
                      <TableCell colSpan={4} className="text-center text-neutral-500">
                        当前筛选条件下无匹配用户
                      </TableCell>
                    </TableRow>
                  ) : (
                    users.map((u) => (
                      <TableRow key={u.userId}>
                        <TableCell>
                          <div className="flex items-center gap-2">
                            <span className="font-medium text-neutral-900">
                              {u.email.length > 0 ? u.email : u.userId}
                            </span>
                            {u.isGuest ? <Badge variant="outline">访客</Badge> : null}
                          </div>
                          {u.email.length > 0 ? (
                            <div className="text-xs text-neutral-400">{u.userId}</div>
                          ) : null}
                        </TableCell>
                        <TableCell>{u.skillCount}</TableCell>
                        <TableCell>
                          {u.matchedSkills.length === 0 ? (
                            <span className="text-xs text-neutral-400">全部用户</span>
                          ) : (
                            <div className="flex flex-wrap gap-1">
                              {u.matchedSkills.map((hit) => (
                                <Badge key={`${u.userId}-${hit.keyword}`} variant="secondary">
                                  {hit.keyword}: {hit.totalHits}次 ·{' '}
                                  {LEVEL_LABELS[hit.level] ?? hit.level} (#{hit.rank}/
                                  {hit.totalUsers})
                                </Badge>
                              ))}
                            </div>
                          )}
                        </TableCell>
                        <TableCell>
                          <div className="flex flex-wrap gap-1">
                            {u.activeAgents.map((agent) => (
                              <Badge key={`${u.userId}-${agent}`} variant="outline">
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
            </div>

            <div className="flex items-center justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setPage((p) => Math.max(0, p - 1))}
                disabled={page === 0 || loadingUsers}
              >
                上一页
              </Button>
              <Button
                type="button"
                variant="outline"
                size="sm"
                onClick={() => setPage((p) => (p + 1 < totalPages ? p + 1 : p))}
                disabled={page + 1 >= totalPages || totalUsers === 0 || loadingUsers}
              >
                下一页
              </Button>
            </div>
          </div>
        </div>

        {/* Footer */}
        <div className="flex items-center justify-between border-t border-neutral-200 bg-neutral-50 px-6 py-3">
          <span className="text-xs text-neutral-500">
            确认后将通过全部已注册通知渠道各推送一次
          </span>
          <div className="flex gap-2">
            <Button type="button" variant="outline" onClick={onClose}>
              关闭
            </Button>
            <Button
              type="button"
              onClick={() => setConfirmOpen(true)}
              disabled={totalUsers === 0 || loadingUsers || pushing}
            >
              <Send className="mr-1.5 h-4 w-4" />
              推送（{totalUsers} 人）
            </Button>
          </div>
        </div>
      </div>

      {/* Secondary Confirmation Dialog */}
      {confirmOpen ? (
        <div
          className="fixed inset-0 z-[60] flex items-center justify-center bg-black/40 p-4"
          role="alertdialog"
          aria-modal="true"
          aria-label="确认批量推送"
        >
          <div className="w-full max-w-md rounded-xl border border-neutral-200 bg-white p-6 shadow-2xl">
            <h3 className="text-base font-semibold text-neutral-900">确认推送职位？</h3>
            <p className="mt-2 text-sm text-neutral-600">
              即将把职位{' '}
              <span className="font-medium text-neutral-900">
                {activeJob.title}（{activeJob.company}）
              </span>{' '}
              推送给 <span className="font-semibold text-neutral-900">{totalUsers}</span>{' '}
              位匹配用户。
            </p>
            <p className="mt-2 rounded-md bg-amber-50 px-3 py-2 text-xs text-amber-800">
              本次操作将通过系统全部已注册渠道各推送一次（如 <code>in_app</code>、
              <code>feishu</code> 等），并在各渠道独立记录触达状态。
            </p>
            {rules.length > 0 ? (
              <div className="mt-3 flex flex-wrap gap-1.5">
                {rules.map((r) => (
                  <Badge key={`confirm-${r.keyword}`} variant="secondary">
                    {r.keyword} · {LEVEL_LABELS[r.level] ?? r.level}
                  </Badge>
                ))}
              </div>
            ) : null}
            <div className="mt-5 flex justify-end gap-2">
              <Button
                type="button"
                variant="outline"
                onClick={() => setConfirmOpen(false)}
                disabled={pushing}
              >
                返回修改
              </Button>
              <Button
                type="button"
                onClick={() => void handleConfirmPush()}
                disabled={pushing}
              >
                {pushing ? '推送中...' : '确认推送'}
              </Button>
            </div>
          </div>
        </div>
      ) : null}
    </div>
  );
}
