import { AdminSessionProvider } from '@/components/admin-session-provider';
import type { Metadata } from 'next';
import type * as React from 'react';
import './globals.css';

export const metadata: Metadata = {
  title: "it's you~ (isy) Admin Console",
  description: 'Manage jobs, user capability profiles, agent registry, and audit logs.',
};

export default function RootLayout({
  children,
}: Readonly<{
  children: React.ReactNode;
}>) {
  return (
    <html lang="zh-CN">
      <body className="min-h-screen bg-neutral-50 text-neutral-950 antialiased">
        <AdminSessionProvider>{children}</AdminSessionProvider>
      </body>
    </html>
  );
}
