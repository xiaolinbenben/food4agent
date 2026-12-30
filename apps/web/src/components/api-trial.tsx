import { useState, type FormEvent } from "react";
import { ApiError, fetchToken } from "@/console/api";
import { useSession } from "@/console/session";
import { Button } from "@/components/ui/button";
import { Card, CardContent } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import type { Endpoint } from "./agent-docs";

export function ApiTrial({ api }: { api: Endpoint }) {
  const session = useSession();
  const [expired, setExpired] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [result, setResult] = useState<Record<string, unknown>>();
  const login = `/login?next=${encodeURIComponent(window.location.pathname + window.location.search)}`;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const fields = new FormData(event.currentTarget);
    setBusy(true);
    setResult(undefined);
    setError("");
    try {
      const { token } = await fetchToken();
      const headers = new Headers({ Authorization: `Bearer ${token}` });
      const url = new URL(`/api/${api.id}`, window.location.origin);
      let body: File | string | undefined;
      if (api.id === "search") {
        url.searchParams.set("q", String(fields.get("q")));
        url.searchParams.set("limit", String(fields.get("limit")));
      } else if (api.id === "resize") {
        const file = fields.get("image");
        if (!(file instanceof File) || !file.size) throw new Error("请选择 PNG 或 JPEG 图片");
        if (file.size > 5 * 1024 * 1024) throw new Error("图片不能超过 5 MiB");
        url.searchParams.set("size", String(fields.get("size")));
        body = file;
      } else {
        headers.set("Content-Type", "application/json");
        body = JSON.stringify({ to: fields.get("to"), subject: fields.get("subject"), body: fields.get("body"), send: false });
      }
      const response = await fetch(url, { method: api.method, headers, body });
      const payload = await response.json();
      if (!response.ok || !payload.success) throw new Error(payload.message || "请求失败");
      setResult(payload.data);
    } catch (caught) {
      if (caught instanceof ApiError && caught.status === 401) setExpired(true);
      else setError(caught instanceof Error ? caught.message : "请求失败");
    } finally {
      setBusy(false);
    }
  }

  return (
    <Card id="trial" className="scroll-mt-28">
      <CardContent className="space-y-4 p-5 md:p-6">
        <h2 className="text-xl font-black">在线试用</h2>
        {session.status === "loading" ? <p>正在检查登录状态…</p> : !session.account || expired ? (
          <>
            <p className="text-sm text-muted-foreground">{expired ? "登录已过期，请重新登录。" : "登录后即可使用账号令牌试用此接口。"}</p>
            <Button asChild><a href={login}>登录后试用</a></Button>
          </>
        ) : (
          <>
            <p className="text-sm text-muted-foreground">自动使用当前账号的<a className="font-bold underline" href={`/${session.account.user_id}/token`}>访问令牌</a>。</p>
            <form className="grid grid-cols-1 gap-4 text-sm font-bold [&_label]:grid [&_label]:grid-cols-1 [&_label]:gap-2" onSubmit={submit}>
              {api.id === "search" && <>
                <label>搜索关键词<Input name="q" placeholder="例如 hello-world" maxLength={100} required /></label>
                <label>最多返回条数<Input name="limit" type="number" min="1" max="20" defaultValue="5" required /></label>
              </>}
              {api.id === "resize" && <>
                <label>选择图片（PNG 或 JPEG，最大 5 MiB）<Input className="py-2 file:mr-2 file:font-bold" name="image" type="file" accept="image/png,image/jpeg" required /></label>
                <label>最长边像素<Input name="size" type="number" min="1" max="1600" defaultValue="800" required /></label>
              </>}
              {api.id === "email" && <>
                <label>收件人邮箱<Input name="to" type="email" placeholder="you@example.com" required /></label>
                <label>邮件主题<Input name="subject" maxLength={120} required /></label>
                <label>邮件正文<Textarea name="body" maxLength={2000} required /></label>
                <p className="font-normal text-muted-foreground">试用只生成草稿，不发送邮件。</p>
              </>}
              <Button type="submit" disabled={busy}>{busy ? "请求中…" : { search: "搜索", resize: "处理图片", email: "生成草稿" }[api.id]}</Button>
            </form>
            {error && <p role="alert" className="font-bold text-destructive">{error}</p>}
            {result && <div className="space-y-2" role="status">
              <h3 className="font-bold">返回结果</h3>
              {api.id === "resize" ? (
                <a className="block underline" download="resized.png" href={`data:image/png;base64,${result.png_base64}`}>
                  下载 PNG（{String(result.width)} × {String(result.height)}）
                </a>
              ) : <pre className="max-h-96 overflow-auto whitespace-pre-wrap bg-muted p-3 text-sm">{JSON.stringify(result, null, 2)}</pre>}
            </div>}
          </>
        )}
      </CardContent>
    </Card>
  );
}
