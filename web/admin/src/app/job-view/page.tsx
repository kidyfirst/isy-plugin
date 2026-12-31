'use client';

import { Badge } from '@/components/ui/badge';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import {
  AdminOpenJobByTicketRequest,
  type AdminOpenJobByTicketReply,
} from '@/generated/proto/push/v1/push';
import { adminClient } from '@/lib/api';
import { AlertCircle, Building2, ExternalLink, MapPin } from 'lucide-react';
import { useSearchParams } from 'next/navigation';
import { Suspense, useEffect, useState } from 'react';

function JobViewContent() {
  const searchParams = useSearchParams();
  const ticket = searchParams.get('ticket') ?? '';

  const [loading, setLoading] = useState(true);
  const [data, setData] = useState<AdminOpenJobByTicketReply | null>(null);
  const [errorMsg, setErrorMsg] = useState('');

  useEffect(() => {
    let active = true;
    async function load(): Promise<void> {
      if (ticket.trim().length === 0) {
        setData(null);
        setErrorMsg('链接缺少有效的推送票据参数（?ticket=...）');
        setLoading(false);
        return;
      }
      setLoading(true);
      setErrorMsg('');
      try {
        const reply = await adminClient.openJobByTicket(
          AdminOpenJobByTicketRequest.create({ ticket: ticket.trim() }),
        );
        if (!active) {
          return;
        }
        setData(reply);
      } catch (err: unknown) {
        if (!active) {
          return;
        }
        setErrorMsg(err instanceof Error ? err.message : '加载职位详情失败');
      } finally {
        if (active) {
          setLoading(false);
        }
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [ticket]);

  const salaryText =
    data !== null && (data.salaryMinK > 0 || data.salaryMaxK > 0)
      ? `${data.salaryMinK}k - ${data.salaryMaxK}k`
      : '面议';

  return (
    <main className="min-h-screen bg-neutral-50 px-4 py-10">
      <div className="mx-auto max-w-2xl space-y-4">
        <div className="flex items-center gap-2.5 px-1">
          <img src="/logo.svg" alt="it's you~" className="h-7 w-7" />
          <span className="text-sm font-semibold text-neutral-900">it&apos;s you~ (isy)</span>
          <span className="text-xs text-neutral-400">精选机会推荐</span>
        </div>

        {loading ? (
          <Card>
            <CardContent className="py-16 text-center text-sm text-neutral-500">
              正在校验票据并加载职位详情...
            </CardContent>
          </Card>
        ) : errorMsg.length > 0 || data === null || !data.valid ? (
          <Card>
            <CardHeader>
              <div className="flex items-center gap-2 text-red-600">
                <AlertCircle className="h-5 w-5" />
                <CardTitle>无法查看该职位</CardTitle>
              </div>
              <CardDescription>
                {errorMsg.length > 0 ? errorMsg : (data?.reason ?? '票据无效或已过期')}
              </CardDescription>
            </CardHeader>
            <CardContent className="text-xs text-neutral-500">
              仅当URL携带推送时生成的有效票据（且用户与职位匹配）时才会展示详情并计入打开率统计。
            </CardContent>
          </Card>
        ) : (
          <Card>
            <CardHeader className="space-y-3">
              <div className="flex flex-wrap items-start justify-between gap-3">
                <div>
                  <CardTitle className="text-xl">{data.title}</CardTitle>
                  <div className="mt-2 flex flex-wrap items-center gap-3 text-sm text-neutral-600">
                    <span className="inline-flex items-center gap-1">
                      <Building2 className="h-4 w-4 text-neutral-400" />
                      {data.company}
                    </span>
                    <span className="inline-flex items-center gap-1">
                      <MapPin className="h-4 w-4 text-neutral-400" />
                      {data.remote ? `${data.city} / 远程` : data.city || '未标注'}
                    </span>
                  </div>
                </div>
                <div className="text-right">
                  <div className="text-lg font-semibold text-neutral-900">{salaryText}</div>
                  <Badge variant={data.firstOpen ? 'success' : 'outline'} className="mt-1">
                    {data.firstOpen ? '本次打开已计入统计' : '已统计（不重复计数）'}
                  </Badge>
                </div>
              </div>

              {data.tags.length > 0 ? (
                <div className="flex flex-wrap gap-1.5">
                  {data.tags.map((tag) => (
                    <Badge key={tag} variant="secondary">
                      {tag}
                    </Badge>
                  ))}
                </div>
              ) : null}
            </CardHeader>

            <CardContent className="space-y-5">
              <div>
                <h2 className="mb-2 text-sm font-medium text-neutral-900">职位介绍</h2>
                <div className="whitespace-pre-wrap rounded-lg border border-neutral-100 bg-neutral-50 p-4 text-sm leading-6 text-neutral-700">
                  {data.description.length > 0 ? data.description : '暂无详细描述。'}
                </div>
              </div>

              {data.url.length > 0 ? (
                <div className="flex justify-end">
                  <a
                    href={data.url}
                    target="_blank"
                    rel="noopener noreferrer"
                    className="inline-flex h-9 items-center justify-center gap-1.5 rounded-md bg-neutral-900 px-4 text-sm font-medium text-neutral-50 transition-colors hover:bg-neutral-800"
                  >
                    前往原始招聘页
                    <ExternalLink className="h-4 w-4" />
                  </a>
                </div>
              ) : null}
            </CardContent>
          </Card>
        )}
      </div>
    </main>
  );
}

export default function JobViewPage() {
  return (
    <Suspense
      fallback={
        <main className="min-h-screen bg-neutral-50 px-4 py-10">
          <div className="mx-auto max-w-2xl text-center text-sm text-neutral-500">加载中...</div>
        </main>
      }
    >
      <JobViewContent />
    </Suspense>
  );
}
