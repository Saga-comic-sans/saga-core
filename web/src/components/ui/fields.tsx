import type { ReactNode } from "react";
import {
  Checkbox as AriaCheckbox,
  type CheckboxProps,
  FieldError,
  Input as AriaInput,
  type InputProps,
  Label,
  ListBox,
  ListBoxItem,
  type ListBoxItemProps,
  Popover,
  SearchField as AriaSearchField,
  type SearchFieldProps,
  Select as AriaSelect,
  type SelectProps,
  SelectValue,
  Switch as AriaSwitch,
  type SwitchProps,
  Text,
  TextArea as AriaTextArea,
  TextField as AriaTextField,
  type TextFieldProps,
  Button as AriaButton,
  type Key,
} from "react-aria-components";
import { CaretUpDownIcon, CheckIcon, MagnifyingGlassIcon, XIcon } from "@phosphor-icons/react";
import { cx } from "@/lib/cx";

export const fieldClass =
  "h-9 w-full rounded-control border border-input bg-card px-3 text-body text-foreground shadow-field outline-none transition-[border-color,box-shadow] " +
  "placeholder:text-faint-foreground data-[hovered]:border-faint-foreground/60 data-[focused]:border-foreground data-[focused]:ring-2 data-[focused]:ring-foreground/10 " +
  "data-[disabled]:bg-muted data-[disabled]:text-faint-foreground data-[invalid]:border-alert";

export function Input({ className, ...props }: InputProps) {
  return <AriaInput {...props} className={cx(fieldClass, className as string)} />;
}

export function TextField({
  label,
  description,
  errorMessage,
  placeholder,
  multiline,
  className,
  inputClassName,
  ...props
}: TextFieldProps & {
  label?: string;
  description?: string;
  errorMessage?: string;
  placeholder?: string;
  multiline?: boolean;
  className?: string;
  inputClassName?: string;
}) {
  return (
    <AriaTextField {...props} className={cx("flex flex-col gap-1.5", className)}>
      {label && <Label className="text-body-strong">{label}</Label>}
      {multiline ? (
        <AriaTextArea placeholder={placeholder} className={cx(fieldClass, "h-auto min-h-24 py-2 leading-5", inputClassName)} />
      ) : (
        <AriaInput placeholder={placeholder} className={cx(fieldClass, inputClassName)} />
      )}
      {description && <Text slot="description" className="text-meta text-faint-foreground">{description}</Text>}
      <FieldError className="text-meta text-alert">{errorMessage}</FieldError>
    </AriaTextField>
  );
}

export function SearchField({ placeholder, className, ...props }: SearchFieldProps & { placeholder?: string; className?: string }) {
  return (
    <AriaSearchField {...props} aria-label={props["aria-label"] ?? placeholder ?? "Search"} className={cx("group relative flex items-center", className)}>
      <MagnifyingGlassIcon size={16} className="pointer-events-none absolute left-3 text-faint-foreground" aria-hidden />
      <AriaInput placeholder={placeholder} className={cx(fieldClass, "bg-muted pl-9 pr-8 shadow-none [&::-webkit-search-cancel-button]:hidden")} />
      <AriaButton className="absolute right-2 flex size-5 items-center justify-center rounded-full text-faint-foreground outline-none group-data-[empty]:hidden data-[hovered]:bg-subtle">
        <XIcon size={12} />
      </AriaButton>
    </AriaSearchField>
  );
}

export interface SelectOption {
  id: string;
  label: string;
  description?: string;
}

export function Select({
  label,
  options,
  className,
  triggerClassName,
  placeholder,
  ...props
}: Omit<SelectProps<SelectOption>, "children"> & {
  label?: string;
  options: SelectOption[];
  className?: string;
  triggerClassName?: string;
  placeholder?: string;
}) {
  return (
    <AriaSelect {...props} placeholder={placeholder} className={cx("flex flex-col gap-1.5", className)}>
      {label && <Label className="text-body-strong">{label}</Label>}
      <AriaButton className={cx(fieldClass, "flex items-center justify-between gap-2 text-left data-[pressed]:border-foreground", triggerClassName)}>
        <SelectValue className="truncate data-[placeholder]:text-faint-foreground" />
        <CaretUpDownIcon size={14} className="shrink-0 text-faint-foreground" aria-hidden />
      </AriaButton>
      <Popover offset={6} className="glass-strong min-w-[var(--trigger-width)] overflow-auto rounded-panel p-1 outline-none data-[entering]:animate-fade-in">
        <ListBox items={options} className="max-h-72 outline-none">
          {(o) => <Option id={o.id} textValue={o.label}>{o.label}</Option>}
        </ListBox>
      </Popover>
    </AriaSelect>
  );
}

export function Option({ className, children, ...props }: ListBoxItemProps & { children: ReactNode }) {
  return (
    <ListBoxItem
      {...props}
      className={cx(
        "group flex cursor-default items-center justify-between gap-3 rounded-[7px] px-2.5 py-2 text-body outline-none data-[focused]:bg-subtle data-[selected]:font-medium",
        className as string,
      )}
    >
      {(state) => (
        <>
          <span className="truncate">{children}</span>
          {state.isSelected && <CheckIcon size={14} weight="bold" aria-hidden />}
        </>
      )}
    </ListBoxItem>
  );
}

export type { Key };

export function Checkbox({ children, className, ...props }: CheckboxProps & { children?: ReactNode; className?: string }) {
  return (
    <AriaCheckbox {...props} className={cx("group inline-flex cursor-default items-center gap-2 text-body outline-none", className)}>
      {({ isSelected, isIndeterminate }) => (
        <>
          <span
            className={cx(
              "flex size-4 shrink-0 items-center justify-center rounded-[4px] border transition-colors group-data-[focus-visible]:outline-2 group-data-[focus-visible]:outline-offset-2 group-data-[focus-visible]:outline-ring",
              isSelected || isIndeterminate ? "border-primary bg-primary text-primary-foreground" : "border-input bg-card",
            )}
          >
            {isIndeterminate ? <span className="h-0.5 w-2 rounded bg-primary-foreground" /> : isSelected && <CheckIcon size={11} weight="bold" />}
          </span>
          {children}
        </>
      )}
    </AriaCheckbox>
  );
}

export function Switch({ children, className, ...props }: SwitchProps & { children?: ReactNode; className?: string }) {
  return (
    <AriaSwitch {...props} className={cx("group inline-flex cursor-default items-center gap-2.5 text-body outline-none", className)}>
      <span className="flex h-6 w-10 shrink-0 items-center rounded-full bg-input p-0.5 transition-colors duration-200 group-data-[selected]:bg-primary group-data-[focus-visible]:outline-2 group-data-[focus-visible]:outline-offset-2 group-data-[focus-visible]:outline-ring group-data-[disabled]:opacity-50">
        <span className="size-5 rounded-full bg-white shadow-field transition-transform duration-200 ease-out group-data-[selected]:translate-x-4" />
      </span>
      {children}
    </AriaSwitch>
  );
}

/** Label + hint stacked beside a control (settings rows, toggles). */
export function FieldRow({ title, hint, control, className }: { title: ReactNode; hint?: ReactNode; control: ReactNode; className?: string }) {
  return (
    <div className={cx("flex items-center justify-between gap-6", className)}>
      <div className="flex min-w-0 flex-col">
        <span className="text-body-strong">{title}</span>
        {hint && <span className="text-meta text-faint-foreground">{hint}</span>}
      </div>
      {control}
    </div>
  );
}

export type { Key as SelectKey };
