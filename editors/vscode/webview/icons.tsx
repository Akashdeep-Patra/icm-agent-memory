import type { ReactNode } from 'react';

export type IconName =
  | 'logo'
  | 'refresh'
  | 'graph'
  | 'live'
  | 'build'
  | 'play'
  | 'book'
  | 'search'
  | 'pin'
  | 'check'
  | 'alert'
  | 'info'
  | 'chevronRight'
  | 'chevronDown'
  | 'wrench'
  | 'plug'
  | 'server'
  | 'settings'
  | 'folder'
  | 'terminal'
  | 'layers'
  | 'open'
  | 'stage-problem'
  | 'stage-planning'
  | 'stage-implementation'
  | 'stage-testing'
  | 'stage-reflection';

const PATHS: Record<IconName, ReactNode> = {
  logo: (
    <>
      <path
        strokeWidth="1.35"
        d="M8 3 2.96 6.66 4.89 12.59h6.22l1.93-5.93L8 3zM8 3v5.3M8 8.3 2.96 6.66M8 8.3l5.04-1.64M8 8.3l-3.11 4.29M8 8.3l3.11 4.29"
      />
      <g fill="currentColor" stroke="none">
        <circle cx="8" cy="3" r="1.3" />
        <circle cx="2.96" cy="6.66" r="1.2" />
        <circle cx="13.04" cy="6.66" r="1.2" />
        <circle cx="4.89" cy="12.59" r="1.2" />
        <circle cx="11.11" cy="12.59" r="1.2" />
        <circle cx="8" cy="8.3" r="1.85" />
      </g>
    </>
  ),
  refresh: <path d="M13 8a5 5 0 1 1-1.5-3.5M13 2.3v2.9h-2.9" />,
  graph: (
    <>
      <circle cx="3.5" cy="8" r="1.6" />
      <circle cx="12.5" cy="3.5" r="1.6" />
      <circle cx="12.5" cy="12.5" r="1.6" />
      <path d="M5 7.3l6-3.1M5 8.7l6 3.1" />
    </>
  ),
  live: (
    <>
      <circle cx="8" cy="8" r="1.4" />
      <path d="M5.4 5.4a3.7 3.7 0 0 0 0 5.2M10.6 5.4a3.7 3.7 0 0 1 0 5.2M3 3a7.1 7.1 0 0 0 0 10M13 3a7.1 7.1 0 0 1 0 10" />
    </>
  ),
  build: (
    <>
      <path d="M2.5 13.5l1-3.8 6.6-6.6a2 2 0 0 1 2.8 2.8l-6.6 6.6-3.8 1z" />
      <path d="M9.2 4l2.8 2.8" />
    </>
  ),
  play: <path d="M5 3.2l7.2 4.8L5 12.8V3.2z" />,
  book: (
    <>
      <path d="M3 3.2A1.2 1.2 0 0 1 4.2 2H13v10.4H4.2A1.2 1.2 0 0 0 3 13.6V3.2z" />
      <path d="M3 11.9a1.2 1.2 0 0 1 1.2-1.2H13" />
    </>
  ),
  search: (
    <>
      <circle cx="7" cy="7" r="4" />
      <path d="M10 10l3.6 3.6" />
    </>
  ),
  pin: (
    <>
      <path d="M9.8 2.2l4 4-2 .5-2.5 2.5-.3 2.4-1.3-1.3-3.4 3.4" />
      <path d="M5.9 8.4L2.7 5.2" />
    </>
  ),
  check: (
    <>
      <circle cx="8" cy="8" r="5.6" />
      <path d="M5.4 8.2l1.8 1.8 3.5-3.9" />
    </>
  ),
  alert: (
    <>
      <path d="M8 2.2l6 10.6H2L8 2.2z" />
      <path d="M8 6.1v3.3M8 11.2v.2" />
    </>
  ),
  info: (
    <>
      <circle cx="8" cy="8" r="5.6" />
      <path d="M8 7.2v3.4M8 5.1v.2" />
    </>
  ),
  chevronRight: <path d="M6 3.5L10.5 8 6 12.5" />,
  chevronDown: <path d="M3.5 6L8 10.5 12.5 6" />,
  wrench: (
    <path d="M10.7 2.2a3 3 0 0 0-3.5 4.2L2.6 11v2.4h2.4l4.6-4.6a3 3 0 0 0 4.2-3.5l-1.9 1.9-1.9-.4-.4-1.9 1.9-1.9z" />
  ),
  plug: (
    <>
      <path d="M6 2.5v3M10 2.5v3M4.2 5.5h7.6v1.8a3.8 3.8 0 0 1-7.6 0V5.5z" />
      <path d="M8 11.1v2.4" />
    </>
  ),
  server: (
    <>
      <rect x="2.5" y="2.5" width="11" height="4.2" rx="1.2" />
      <rect x="2.5" y="9.3" width="11" height="4.2" rx="1.2" />
      <path d="M5 4.6h.2M5 11.4h.2M8 4.6h3.2M8 11.4h3.2" />
    </>
  ),
  settings: (
    <>
      <circle cx="8" cy="8" r="2.2" />
      <path d="M8 1.8v1.8M8 12.4v1.8M1.8 8h1.8M12.4 8h1.8M3.6 3.6l1.3 1.3M11.1 11.1l1.3 1.3M12.4 3.6l-1.3 1.3M4.9 11.1l-1.3 1.3" />
    </>
  ),
  folder: (
    <path d="M2.5 4.2A1.2 1.2 0 0 1 3.7 3h2.6l1.3 1.5h4.7a1.2 1.2 0 0 1 1.2 1.2v6.1a1.2 1.2 0 0 1-1.2 1.2H3.7a1.2 1.2 0 0 1-1.2-1.2V4.2z" />
  ),
  terminal: (
    <>
      <rect x="2.2" y="3" width="11.6" height="10" rx="1.4" />
      <path d="M5 6.2l2 1.8-2 1.8M8.5 10H11" />
    </>
  ),
  layers: <path d="M8 2L2.2 5 8 8l5.8-3L8 2zM2.5 8L8 11l5.5-3M2.5 11L8 14l5.5-3" />,
  open: <path d="M4.5 11.5l7-7M6 4.5h5.5V10" />,
  'stage-problem': (
    <>
      <circle cx="8" cy="8" r="5.4" />
      <circle cx="8" cy="8" r="2.1" />
      <path d="M8 1.6v2M8 12.4v2M1.6 8h2M12.4 8h2" />
    </>
  ),
  'stage-planning': (
    <>
      <circle cx="3.2" cy="12" r="1.3" />
      <circle cx="12.8" cy="12" r="1.3" />
      <path d="M3.2 12c3.2 0 2-8 5-8s1.8 8 4.6 8" />
    </>
  ),
  'stage-implementation': <path d="M5.5 4.5L2 8l3.5 3.5M10.5 4.5L14 8l-3.5 3.5M9.2 3.2l-2.4 9.6" />,
  'stage-testing': (
    <>
      <path d="M6 2h4M6.5 2v4.2L3.2 12.4A1 1 0 0 0 4.1 14h7.8a1 1 0 0 0 .9-1.6L9.5 6.2V2" />
      <path d="M4.8 10.5h6.4" />
    </>
  ),
  'stage-reflection': (
    <>
      <path d="M8 1.8l1.5 4.2 4.2 1.5-4.2 1.5L8 13.2 6.5 9 2.3 7.5 6.5 6 8 1.8z" />
    </>
  ),
};

export function Icon({
  name,
  size = 14,
  className,
}: {
  name: IconName;
  size?: number;
  className?: string;
}) {
  const isLogo = name === 'logo';
  return (
    <svg
      className={`icon${className ? ` ${className}` : ''}`}
      width={isLogo ? size : size}
      height={isLogo ? size : size}
      viewBox={isLogo ? '0 0 24 24' : '0 0 16 16'}
      fill="none"
      stroke="currentColor"
      strokeWidth={isLogo ? 1.6 : 1.4}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      {PATHS[name]}
    </svg>
  );
}
