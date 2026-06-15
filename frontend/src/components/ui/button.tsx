import * as React from "react";
import { cn } from "../../lib/utils";

type ButtonProps = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: "primary" | "secondary" | "destructive" | "ghost";
  size?: "default" | "sm" | "icon";
};

export function Button({ className, variant = "primary", size = "default", ...props }: ButtonProps) {
  return (
    <button
      className={cn(
        "inline-flex shrink-0 items-center justify-center rounded-md text-sm font-medium transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary disabled:pointer-events-none disabled:opacity-50",
        size === "icon" ? "h-9 w-9 p-0" : size === "sm" ? "h-8 px-2.5" : "h-9 px-3",
        variant === "primary" ? "bg-primary text-primary-foreground hover:bg-primary/90" : "",
        variant === "secondary" ? "border border-border bg-card text-foreground hover:bg-muted" : "",
        variant === "destructive" ? "button-destructive" : "",
        variant === "ghost" ? "text-foreground hover:bg-muted" : "",
        className,
      )}
      {...props}
    />
  );
}
