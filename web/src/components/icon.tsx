/** A 16px stroke icon drawn by one path. */
export function Icon({ d, className = "size-4" }: { d: string; className?: string }) {
  return (
    <svg viewBox="0 0 16 16" fill="none" stroke="currentColor" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round" aria-hidden className={`flex-none ${className}`}>
      <path d={d} />
    </svg>
  );
}

export const panel = "M2.5 3h11v10h-11zM6.2 3v10";
export const compose = "M8 3H4a1.5 1.5 0 0 0-1.5 1.5V12A1.5 1.5 0 0 0 4 13.5h7.5A1.5 1.5 0 0 0 13 12V8M12.2 2.3a1.06 1.06 0 0 1 1.5 1.5L8.5 9l-2 .5.5-2z";
export const search = "M7 11.5a4.5 4.5 0 1 0 0-9 4.5 4.5 0 0 0 0 9ZM10.5 10.5 13.5 13.5";
export const eye = "M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8ZM10 8a2 2 0 1 1-4 0 2 2 0 0 1 4 0Z";
export const ellipsis = "M3 8h.01M8 8h.01M13 8h.01";
export const cross = "M4 4l8 8M12 4l-8 8";
export const check = "M3 8.5l3 3 7-7";
export const chevron = "M6 3.5 10.5 8 6 12.5";
export const user = "M10.5 5a2.5 2.5 0 1 1-5 0 2.5 2.5 0 0 1 5 0ZM3 13.5v-1a3 3 0 0 1 3-3h4a3 3 0 0 1 3 3v1";
export const people = "M8.25 5.25a2.25 2.25 0 1 1-4.5 0 2.25 2.25 0 0 1 4.5 0ZM1.75 13v-.75a2.75 2.75 0 0 1 2.75-2.75h3a2.75 2.75 0 0 1 2.75 2.75V13M10.5 3.1a2.25 2.25 0 0 1 0 4.3M12.25 9.7a2.75 2.75 0 0 1 2 2.6V13";
export const list = "M6 4h7.5M6 8h7.5M6 12h7.5M2.5 4h.01M2.5 8h.01M2.5 12h.01";
export const code = "M5.5 4.5 2 8l3.5 3.5M10.5 4.5 14 8l-3.5 3.5";
export const link = "M6.8 9.2a2.6 2.6 0 0 0 3.7 0l2.3-2.3a2.6 2.6 0 0 0-3.7-3.7l-.9.9M9.2 6.8a2.6 2.6 0 0 0-3.7 0L3.2 9.1a2.6 2.6 0 0 0 3.7 3.7l.9-.9";
export const outside = "M5 11l6-6M6 5h5v5";
export const pencil = "M3 13l.7-3L10.8 2.9a1.2 1.2 0 0 1 1.7 0l.6.6a1.2 1.2 0 0 1 0 1.7L6 12.3 3 13ZM9.5 4.2l2.3 2.3";
export const todoList = "M7 3.75a3.1 3.1 0 1 1-6.2 0 3.1 3.1 0 0 1 6.2 0ZM2.5 3.9l1 1 1.8-2.1M7 12.25a3.1 3.1 0 1 1-6.2 0 3.1 3.1 0 0 1 6.2 0ZM10 3.75h5M10 12.25h5";
export const codeBlock = "M3.5 2h9A1.5 1.5 0 0 1 14 3.5v9a1.5 1.5 0 0 1-1.5 1.5h-9A1.5 1.5 0 0 1 2 12.5v-9A1.5 1.5 0 0 1 3.5 2ZM6.5 6l-2 2 2 2M9.5 6l2 2-2 2";
export const italic = "M6.5 3h6M3.5 13h6M9.5 3l-3 10";
export const strikethrough = "M11.5 4.5C11 3.3 9.7 2.5 8 2.5c-2 0-3.5 1-3.5 2.6 0 1.4 1.2 2.2 3.5 2.9s3.5 1.5 3.5 2.9c0 1.6-1.5 2.6-3.5 2.6-1.7 0-3-.8-3.5-2M2.5 8h11";
export const undo = "M5.5 3l-3 3 3 3M2.5 6h7a3.75 3.75 0 0 1 0 7.5H7";
export const clearFormatting = "M2 4V2.5h9V4M6.5 2.5v11M5 13.5h3M10.5 10.5l4 4M14.5 10.5l-4 4";
