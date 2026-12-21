import { useRef, type ChangeEvent } from "react";
import { Upload } from "lucide-react";
import { Button, type ButtonProps } from "@/components/ui/button";
import { cn } from "@/lib/utils";

export function UploadZipButton({
  label = "上传技能 zip",
  disabled,
  className,
  onFile,
  ...props
}: Omit<ButtonProps, "onClick" | "type"> & { label?: string; onFile: (file: File) => void }) {
  const inputRef = useRef<HTMLInputElement>(null);

  function change(event: ChangeEvent<HTMLInputElement>) {
    const file = event.target.files?.[0];
    event.target.value = "";
    if (file) onFile(file);
  }

  return (
    <>
      <input ref={inputRef} className="sr-only" type="file" accept=".zip,application/zip" onChange={change} />
      <Button type="button" variant="outline" disabled={disabled} onClick={() => inputRef.current?.click()} {...props} className={cn("bg-card", className)}>
        <Upload />
        {label}
      </Button>
    </>
  );
}
