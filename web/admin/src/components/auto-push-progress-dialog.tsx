'use client';

import { Badge } from '@/components/ui/badge';
import { Button } from '@/components/ui/button';
import type { AutoPushTaskStatus } from '@/generated/proto/push/v1/push';
import { CheckCircle2, Loader2, XCircle } from 'lucide-react';

export interface AutoPushProgressDialogProps {
  readonly task: AutoPushTaskStatus | null;
  readonly acking: boolean;
  readonly errorMsg: string;
  readonly onAck: () => void;
}

function computeProgress(task: AutoPushTaskStatus): number {
  switch (task.status) {
    case 'matching':
      return 18;
    case 'pushing': {
      if (task.matchedUsers <= 0) {
        return 60;
      }
      const ratio = Math.min(1, Math.max(0, task.processedUsers / task.matchedUsers));
      return Math.round(25 + ratio * 75);
    }
    case 'completed':
      return 100;
    case 'failed':
      return 100;
    default:
      return 0;
  }
}

export function AutoPushProgressDialog({
  task,
  acking,
  errorMsg,
  onAck,
}: AutoPushProgressDialogProps) {
  if (task === null || !task.hasTask) {
    return null;
  }

  const isRunning = task.status === 'matching' || task.status === 'pushing';
  const isCompleted = task.status === 'completed';
  const isFailed = task.status === 'failed';
  const isManual = task.mode === 'manual';
  const progress = computeProgress(task);

  const step1Done = task.status !== 'matching';
  const step2Done = task.status === 'completed' || (task.status === 'pushing' && task.matchedUsers >= 0);
  const step3Active = task.status === 'pushing';
  const step3Done = task.status === 'completed';

  return (
    <div
      className="fixed inset-0 z-[55] flex items-center justify-center bg-black/50 p-4"
      role="dialog"
      aria-modal="true"
      aria-label="推送任务进度"
    >
      <div className="w-full max-w-lg rounded-xl border border-neutral-200 bg-white p-6 shadow-2xl">
        <div className="flex items-start justify-between gap-3">
          <div>
            <h2 className="text-lg font-semibold text-neutral-900">
              {isManual ? '手动批量推送任务' : '自动推送任务'}
            </h2>
            <p className="mt-0.5 text-sm text-neutral-500">
              {task.jobTitle}
              {task.jobCompany.length > 0 ? ` · ${task.jobCompany}` : ''}
            </p>
            {task.operatorName.length > 0 ? (
              <p className="mt-0.5 text-xs text-neutral-400">发起人：{task.operatorName}</p>
            ) : null}
          </div>
          <Badge variant={isCompleted ? 'success' : isFailed ? 'outline' : 'secondary'}>
            {isManual ? '手动筛选' : `匹配度 ≥ ${Math.round(task.minScore || 90)}%`}
          </Badge>
        </div>

        {/* Stepper */}
        <div className="mt-5 flex items-center gap-2 text-xs">
          <span
            className={
              step1Done
                ? 'font-medium text-emerald-700'
                : 'font-medium text-neutral-900'
            }
          >
            {step1Done ? '✓ 匹配完成' : '● 匹配中'}
          </span>
          <span className="text-neutral-300">→</span>
          <span
            className={
              step2Done
                ? 'font-medium text-emerald-700'
                : 'text-neutral-400'
            }
          >
            {task.status === 'matching' ? '待匹配' : `匹配 ${task.matchedUsers} 用户`}
          </span>
          <span className="text-neutral-300">→</span>
          <span
            className={
              step3Done
                ? 'font-medium text-emerald-700'
                : step3Active
                  ? 'font-medium text-neutral-900'
                  : 'text-neutral-400'
            }
          >
            {step3Done
              ? `已推送 ${task.processedUsers}/${task.matchedUsers}`
              : step3Active
                ? `推送用户 ${task.processedUsers}/${task.matchedUsers}`
                : '待推送'}
          </span>
        </div>

        {/* Progress Bar */}
        <div className="mt-4">
          <div className="h-2.5 w-full overflow-hidden rounded-full bg-neutral-100">
            <div
              className={`h-full rounded-full transition-all duration-300 ${
                isFailed
                  ? 'bg-red-500'
                  : isCompleted
                    ? 'bg-emerald-500'
                    : 'bg-neutral-900'
              }`}
              style={{ width: `${progress}%` }}
            />
          </div>
          <div className="mt-2 flex items-center justify-between text-xs text-neutral-500">
            <span className="flex items-center gap-1.5">
              {isRunning ? <Loader2 className="h-3.5 w-3.5 animate-spin text-neutral-700" /> : null}
              {isCompleted ? <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" /> : null}
              {isFailed ? <XCircle className="h-3.5 w-3.5 text-red-600" /> : null}
              <span>{task.message || (isRunning ? '任务处理中...' : '')}</span>
            </span>
            <span>{progress}%</span>
          </div>
        </div>

        {/* Summary when completed */}
        {isCompleted ? (
          <div className="mt-4 rounded-lg border border-emerald-200 bg-emerald-50 px-4 py-3 text-sm text-emerald-900">
            <p className="font-medium">
              总共推送 {task.matchedUsers} 位用户，成功 {task.successUsers} 位
            </p>
            <p className="mt-1 text-xs text-emerald-700">
              全渠道投递 {task.deliveryCount} 次 · 实时触达 {task.reachedCount} 次（渠道：
              {task.channels.join(', ') || '无'}）
            </p>
          </div>
        ) : null}

        {isFailed ? (
          <div className="mt-4 rounded-lg border border-red-200 bg-red-50 px-4 py-3 text-sm text-red-700">
            {task.message || '自动推送任务执行失败'}
          </div>
        ) : null}

        {errorMsg.length > 0 ? (
          <p className="mt-3 text-xs text-red-600">{errorMsg}</p>
        ) : null}

        <div className="mt-5 flex items-center justify-between">
          <span className="text-xs text-neutral-400">
            {isRunning ? '任务执行中，暂不可同时推送其他职位' : '点击确认后结束本次任务'}
          </span>
          {isRunning ? (
            <Button type="button" variant="outline" disabled>
              <Loader2 className="mr-1.5 h-3.5 w-3.5 animate-spin" />
              推送中...
            </Button>
          ) : (
            <Button type="button" onClick={onAck} disabled={acking}>
              {acking ? '确认中...' : '确认'}
            </Button>
          )}
        </div>
      </div>
    </div>
  );
}
