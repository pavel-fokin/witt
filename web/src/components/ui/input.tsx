// A text input. Height and type size follow the pointer like Button; 16px on touch stops iOS zooming on focus.
export function Input({ className = "", ...props }: React.ComponentProps<"input">) {
  return (
    <input
      className={`h-11 w-full rounded-md border border-border bg-bg px-3 text-base text-text placeholder:text-muted pointer-fine:h-8 pointer-fine:text-sm ${className}`}
      {...props}
    />
  );
}
