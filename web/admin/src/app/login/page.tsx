'use client';

import { ROLE_PRESETS, useAdminSession } from '@/components/admin-session-provider';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { getAdminApiBaseUrl } from '@/lib/api';
import { ProtoHttpError } from '@isy/pb-to-ts';
import { Eye, EyeOff } from 'lucide-react';
import { useRouter } from 'next/navigation';
import type * as React from 'react';
import { useState } from 'react';

export default function LoginPage() {
  const router = useRouter();
  const session = useAdminSession();
  const [username, setUsername] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [errorMessage, setErrorMessage] = useState('');
  const [submitting, setSubmitting] = useState(false);

  async function handleSubmit(event: React.FormEvent<HTMLFormElement>): Promise<void> {
    event.preventDefault();
    const cleanUsername = username.trim();
    if (cleanUsername.length < 3) {
      setErrorMessage('请输入账号（至少 3 位）。');
      return;
    }
    if (password.length < 6) {
      setErrorMessage('请输入密码（至少 6 位）。');
      return;
    }
    setSubmitting(true);
    setErrorMessage('');
    try {
      const role = await session.login(cleanUsername, password);
      router.replace(ROLE_PRESETS[role].defaultRoute);
    } catch (err: unknown) {
      if (err instanceof ProtoHttpError) {
        if (
          err.code === 502 ||
          err.code === 1001001 ||
          err.code === 2001001 ||
          err.status === 401
        ) {
          setErrorMessage(err.msg ?? '账号或密码错误。');
        } else {
          const codeLabel =
            err.code !== undefined ? `code ${String(err.code)}` : `HTTP ${String(err.status)}`;
          setErrorMessage(`登录失败（${codeLabel}）：${err.msg ?? (err.bodyText || err.message)}`);
        }
      } else {
        const detail = err instanceof Error ? err.message : String(err);
        setErrorMessage(`登录请求失败（${getAdminApiBaseUrl()}）：${detail}`);
      }
    } finally {
      setSubmitting(false);
    }
  }

  return (
    <main className="flex min-h-screen items-center justify-center bg-neutral-50 p-4">
      <Card className="w-full max-w-sm">
        <CardHeader>
          <div className="mb-1 flex items-center gap-2.5">
            <img src="/logo.svg" alt="it's you~" className="h-8 w-8 shrink-0" />
            <CardTitle>it&apos;s you~ (isy) 管理后台</CardTitle>
          </div>
          <CardDescription>使用管理员或授权账号登录</CardDescription>
        </CardHeader>
        <CardContent>
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-1.5">
              <label htmlFor="admin-username" className="text-xs font-medium text-neutral-700">
                账号
              </label>
              <Input
                id="admin-username"
                autoComplete="username"
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                placeholder="admin"
              />
            </div>
            <div className="space-y-1.5">
              <label htmlFor="admin-password" className="text-xs font-medium text-neutral-700">
                密码
              </label>
              <div className="relative">
                <Input
                  id="admin-password"
                  type={showPassword ? 'text' : 'password'}
                  autoComplete="current-password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="••••••••"
                  className="pr-10"
                />
                <button
                  type="button"
                  onClick={() => setShowPassword((prev) => !prev)}
                  aria-label={showPassword ? '隐藏密码' : '显示密码'}
                  className="absolute inset-y-0 right-0 flex w-9 items-center justify-center text-neutral-400 transition-colors hover:text-neutral-700 focus-visible:text-neutral-900 focus-visible:outline-none"
                >
                  {showPassword ? <EyeOff className="h-4 w-4" /> : <Eye className="h-4 w-4" />}
                </button>
              </div>
            </div>
            {errorMessage.length > 0 ? (
              <p className="text-xs text-red-600">{errorMessage}</p>
            ) : null}
            <Button type="submit" className="w-full" disabled={submitting}>
              {submitting ? '登录中...' : '登录'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </main>
  );
}
