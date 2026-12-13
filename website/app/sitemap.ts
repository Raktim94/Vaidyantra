import type { MetadataRoute } from 'next';

export default function sitemap(): MetadataRoute.Sitemap {
  const url = process.env.NEXT_PUBLIC_SITE_URL;
  if (!url) return [];
  const base = url.replace(/\/$/, '');
  return [
    { url: base, changeFrequency: 'monthly', priority: 1 },
    ...['privacy', 'terms', 'accessibility'].map((p) => ({ url: `${base}/${p}`, changeFrequency: 'yearly' as const, priority: 0.3 })),
  ];
}
