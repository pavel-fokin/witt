/** A 16px stroke icon drawn by one path. */
export function Icon({ d, className = "size-4" }: { d: string; className?: string }) {
  return (
    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden className={`flex-none ${className}`}>
      <path d={d} />
    </svg>
  );
}

export const plus = "M8 3v10M3 8h10";
export const search = "M7 11.5a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9ZM10.5 10.5 13.5 13.5";
export const ellipsis = "M3 8h.01M8 8h.01M13 8h.01";
export const cross = "M4 4l8 8M12 4l-8 8";
export const check = "M3 8.5l3 3 7-7";
export const chevron = "M6 3.5 10.5 8 6 12.5";
export const user = "M10.5 5a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0ZM3 13.5v-1a3 3 0 0 1 3-3h4a3 3 0 0 1 3 3v1";
export const trash = "M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.5 8.5h6l.5-8.5";
export const pencil = "M10.5 2 14 5.5 5.5 14 1.5 14.5 2 10.5Z";
export const scissors = "M5.6 4.2a2 2 0 1 1-4 0 2 2 0 0 1 4 0ZM5.6 11.8a2 2 0 1 1-4 0 2 2 0 0 1 4 0ZM5.2 5.4 14 12.5M5.2 10.6 14 3.5";
export const list = "M6 4h7.5M6 8h7.5M6 12h7.5M2.5 4h.01M2.5 8h.01M2.5 12h.01";
export const code = "M5.5 4.5 2 8l3.5 3.5M10.5 4.5 14 8l-3.5 3.5";
