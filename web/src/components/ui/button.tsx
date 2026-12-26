type Variant = "primary" | "accent" | "secondary" | "ghost";
type Size = "default" | "icon";

const base =
  "inline-flex cursor-pointer items-center justify-center gap-2 rounded-md text-base whitespace-nowrap transition-colors disabled:cursor-not-allowed disabled:opacity-50 aria-disabled:cursor-not-allowed aria-disabled:opacity-50 pointer-fine:text-sm pointer-coarse:[&>svg]:size-5";

// primary: the one main action of a screen; accent: the same where attention must stay, as while editing; secondary: an ordinary action; ghost: a quiet action in a toolbar or panel.
// A pressed ghost is a step stronger than one that is on, so a press is seen on that too.
const variants: Record<Variant, string> = {
  primary: "bg-text font-semibold text-bg hover:bg-text/85",
  accent: "bg-accent font-semibold text-bg hover:bg-accent/85",
  secondary: "border border-border bg-surface text-text hover:border-muted",
  ghost: "text-muted hover:bg-border/50 hover:text-text not-disabled:not-aria-disabled:active:bg-border active:duration-0 aria-pressed:bg-selected aria-pressed:text-text",
};

const sizes: Record<Size, string> = {
  default: "",
  icon: "max-md:pointer-coarse:min-w-11",
};

/** Shared by buttons and links. Icon controls have a 44px minimum width in the mobile touch layout. */
export const buttonClass = (variant: Variant, size: Size = "default") =>
  `${base} h-11 px-3 pointer-fine:h-8 ${variants[variant]} ${sizes[size]}`;

type ButtonProps = Omit<React.ComponentProps<"button">, "className"> & { variant: Variant; size?: Size };

export function Button({ variant, size, ...props }: ButtonProps) {
  return <button type="button" className={buttonClass(variant, size)} {...props} />;
}
