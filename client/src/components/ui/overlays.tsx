import type { ReactElement, ReactNode } from "react";
import {
  Dialog as AriaDialog,
  DialogTrigger,
  Heading,
  Menu as AriaMenu,
  MenuItem as AriaMenuItem,
  type MenuItemProps,
  MenuTrigger,
  Modal,
  ModalOverlay,
  OverlayArrow,
  Popover as AriaPopover,
  type PopoverProps,
  Separator,
  Tooltip as AriaTooltip,
  TooltipTrigger,
} from "react-aria-components";
import type { Icon } from "@phosphor-icons/react";
import { XIcon } from "@phosphor-icons/react";
import { cx } from "@/lib/cx";
import { IconButton } from "./button";

export { DialogTrigger, MenuTrigger };

export function Tooltip({ content, children, placement = "top", delay = 300 }: { content: ReactNode; children: ReactElement; placement?: "top" | "bottom" | "left" | "right" | "start" | "end"; delay?: number }) {
  return (
    <TooltipTrigger delay={delay} closeDelay={80}>
      {children}
      <AriaTooltip
        placement={placement}
        offset={8}
        className="max-w-64 rounded-[7px] bg-foreground px-2.5 py-1.5 text-chip text-background shadow-modal data-[entering]:animate-fade-in"
      >
        <OverlayArrow className="group">
          <svg width={8} height={8} viewBox="0 0 8 8" className="fill-foreground group-data-[placement=bottom]:rotate-180 group-data-[placement=left]:-rotate-90 group-data-[placement=right]:rotate-90">
            <path d="M0 0 L4 4 L8 0" />
          </svg>
        </OverlayArrow>
        {content}
      </AriaTooltip>
    </TooltipTrigger>
  );
}

/** Glass-strong popover surface (DESIGN.md §5). */
export function Popover({ className, children, ...props }: PopoverProps & { children: ReactNode; className?: string }) {
  return (
    <AriaPopover
      offset={8}
      {...props}
      className={cx("glass-strong glass-specular rounded-panel outline-none data-[entering]:animate-fade-up", className)}
    >
      {children}
    </AriaPopover>
  );
}

export function Menu<T extends object>({ children, className, ...props }: { children: ReactNode; className?: string; "aria-label"?: string; onAction?: (key: React.Key) => void; items?: Iterable<T> }) {
  return (
    <AriaMenu {...(props as object)} className={cx("min-w-48 p-1 outline-none", className)}>
      {children}
    </AriaMenu>
  );
}

export function MenuItem({ icon: I, shortcut, danger, children, className, ...props }: MenuItemProps & { icon?: Icon; shortcut?: string; danger?: boolean; children: ReactNode; className?: string }) {
  return (
    <AriaMenuItem
      {...props}
      className={cx(
        "flex cursor-default items-center gap-2.5 rounded-[7px] px-2.5 py-2 text-body outline-none data-[focused]:bg-subtle data-[disabled]:opacity-40",
        danger && "text-alert",
        className,
      )}
    >
      {I && <I size={16} className={danger ? "text-alert" : "text-muted-foreground"} aria-hidden />}
      <span className="flex-1 truncate">{children}</span>
      {shortcut && <span className="text-meta text-faint-foreground">{shortcut}</span>}
    </AriaMenuItem>
  );
}

export function MenuSeparator() {
  return <Separator className="my-1 h-px bg-separator" />;
}

/** Centered modal on a dimmed page, with header, body and actions. */
export function Dialog({
  title,
  description,
  children,
  footer,
  size = "md",
  isOpen,
  onOpenChange,
  isDismissable = true,
}: {
  title: ReactNode;
  description?: ReactNode;
  children: ReactNode | ((close: () => void) => ReactNode);
  footer?: (close: () => void) => ReactNode;
  size?: "sm" | "md" | "lg";
  isOpen?: boolean;
  onOpenChange?: (open: boolean) => void;
  isDismissable?: boolean;
}) {
  const w = { sm: "max-w-sm", md: "max-w-lg", lg: "max-w-2xl" }[size];
  return (
    <ModalOverlay
      isOpen={isOpen}
      onOpenChange={onOpenChange}
      isDismissable={isDismissable}
      className="fixed inset-0 z-50 flex items-start justify-center overflow-y-auto bg-foreground/25 px-4 pt-[10vh] data-[entering]:animate-fade-in"
    >
      <Modal className={cx("w-full outline-none data-[entering]:animate-fade-up", w)}>
        <AriaDialog className="rounded-card border border-border bg-popover shadow-modal outline-none">
          {({ close }) => (
            <div className="flex flex-col">
              <div className="flex items-start justify-between gap-4 px-6 pb-2 pt-5">
                <div className="flex flex-col gap-1">
                  <Heading slot="title" className="text-section">{title}</Heading>
                  {description && <p className="text-meta text-faint-foreground">{description}</p>}
                </div>
                <IconButton icon={XIcon} aria-label="Close" size="sm" onPress={close} className="-mr-2 -mt-1" />
              </div>
              <div className="px-6 py-3">{typeof children === "function" ? children(close) : children}</div>
              {footer && <div className="flex items-center justify-end gap-2 border-t border-separator px-6 py-4">{footer(close)}</div>}
            </div>
          )}
        </AriaDialog>
      </Modal>
    </ModalOverlay>
  );
}

/** Right-hand sheet for details and filters. */
export function Drawer({ title, children, isOpen, onOpenChange, width = 440 }: { title: ReactNode; children: ReactNode; isOpen: boolean; onOpenChange: (o: boolean) => void; width?: number }) {
  return (
    <ModalOverlay isOpen={isOpen} onOpenChange={onOpenChange} isDismissable className="fixed inset-0 z-50 bg-foreground/20 data-[entering]:animate-fade-in">
      <Modal className="fixed inset-y-3 right-3 outline-none data-[entering]:animate-fade-up" style={{ width }}>
        <AriaDialog className="glass-strong flex h-full flex-col rounded-card outline-none">
          {({ close }) => (
            <>
              <div className="flex items-center justify-between gap-4 border-b border-separator px-6 py-4">
                <Heading slot="title" className="text-section">{title}</Heading>
                <IconButton icon={XIcon} aria-label="Close" size="sm" onPress={close} />
              </div>
              <div className="flex-1 overflow-y-auto px-6 py-5">{children}</div>
            </>
          )}
        </AriaDialog>
      </Modal>
    </ModalOverlay>
  );
}
