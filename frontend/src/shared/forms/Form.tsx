import type { ComponentProps, ReactNode } from "react";

type Props = Omit<ComponentProps<"form">, "className"> & {
  children: ReactNode;
  extraClass?: string;
};

export function Form({ children, onSubmit, extraClass, ...props }: Props) {
  return (
    <form
      className={`flex flex-col gap-5${extraClass ? ` ${extraClass}` : ""}`}
      onSubmit={(e) => {
        e.preventDefault();
        onSubmit?.(e);
      }}
      {...props}
    >
      {children}
    </form>
  );
}
