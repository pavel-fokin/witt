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
export const cross = "M4 4l8 8M12 4l-8 8";
export const check = "M3 8.5l3 3 7-7";
export const chevron = "M6 3.5 10.5 8 6 12.5";
export const panel = "M3.75 2.75h8.5a2 2 0 0 1 2 2v6.5a2 2 0 0 1-2 2h-8.5a2 2 0 0 1-2-2v-6.5a2 2 0 0 1 2-2ZM6 2.75v10.5";
export const user = "M10.5 5a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0ZM3 13.5v-1a3 3 0 0 1 3-3h4a3 3 0 0 1 3 3v1";
