type Variant = "primary" | "accent" | "secondary" | "ghost";

const base =
  "inline-flex cursor-pointer items-center justify-center gap-2 rounded-md text-sm whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-50";

// primary: the one main action of a screen; accent: the same where attention must stay, as while editing; secondary: an ordinary action; ghost: a quiet action in a toolbar or panel.
const variants: Record<Variant, string> = {
  primary: "bg-text font-semibold text-bg hover:bg-text/85",
  accent: "bg-accent font-semibold text-bg hover:bg-accent/85",
  secondary: "border border-border bg-surface text-text hover:border-muted",
  ghost: "text-muted hover:bg-border/50 hover:text-text aria-pressed:bg-selected aria-pressed:text-text",
};

/** The class of a button, for a link that looks like one. Height follows the pointer: 44px on touch, 32px with a mouse. */
export const buttonClass = (variant: Variant) => `${base} h-11 px-3 pointer-fine:h-8 ${variants[variant]}`;

export const mobileIconButtonClass = `${buttonClass("ghost")} max-md:pointer-coarse:min-w-11 max-md:pointer-coarse:[&>svg]:size-5`;

export function Button({ variant, ...props }: Omit<React.ComponentProps<"button">, "className"> & { variant: Variant }) {
  return <button type="button" className={buttonClass(variant)} {...props} />;
}
