/** Small formatting helpers shared across the UI. */

import { getLang } from './i18n';

export function relTime(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (isNaN(d.getTime())) return iso;
  const diff = Date.now() - d.getTime();
  const zh = getLang() === 'zh';
  const sec = Math.round(diff / 1000);
  if (sec < 45) return zh ? '刚刚' : 'just now';
  const min = Math.round(sec / 60);
  if (min < 60) return zh ? `${min} 分钟前` : `${min}m ago`;
  const hr = Math.round(min / 60);
  if (hr < 24) return zh ? `${hr} 小时前` : `${hr}h ago`;
  const day = Math.round(hr / 24);
  if (day === 1) return zh ? '昨天' : 'yesterday';
  if (day < 7) return zh ? `${day} 天前` : `${day}d ago`;
  const now = new Date();
  const sameYear = d.getFullYear() === now.getFullYear();
  const mm = String(d.getMonth() + 1).padStart(2, '0');
  const dd = String(d.getDate()).padStart(2, '0');
  return sameYear ? `${mm}-${dd}` : `${d.getFullYear()}-${mm}-${dd}`;
}

export function shortDuration(from?: string, to?: string): string {
  if (!from || !to) return '';
  const a = new Date(from).getTime();
  const b = new Date(to).getTime();
  if (isNaN(a) || isNaN(b) || b < a) return '';
  const s = (b - a) / 1000;
  if (s < 60) return `${s.toFixed(s < 10 ? 1 : 0)}s`;
  return `${Math.floor(s / 60)}m${Math.round(s % 60)}s`;
}

export function approxTokens(n?: number): string {
  if (!n) return '0';
  if (n < 1000) return String(n);
  if (n < 1_000_000) return (n / 1000).toFixed(n < 10_000 ? 1 : 0) + 'k';
  return (n / 1_000_000).toFixed(1) + 'M';
}

export function hostOf(url?: string): string {
  if (!url) return '';
  try {
    const u = new URL(url);
    return u.host;
  } catch {
    return url;
  }
}
