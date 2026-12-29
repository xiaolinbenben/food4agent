import { useState, type FormEvent } from "react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { siteOrigin } from "@/catalog";

type ApiResult = { success: boolean; message?: string; data?: Record<string, unknown> };

async function readResult(response: Response): Promise<ApiResult> {
  const result = (await response.json()) as ApiResult;
  if (!response.ok || !result.success) throw new Error(result.message || "请求失败");
  return result;
}

export function Command({ label, text }: { label: string; text: string }) {
  return <div><p className="mb-2 text-sm font-bold">{label}</p><pre className="overflow-x-auto whitespace-pre-wrap break-all border-3 border-foreground bg-muted p-3 font-mono text-sm">{text}</pre></div>;
}

export function AgentAPI() {
  const [query, setQuery] = useState("");
  const [searchResult, setSearchResult] = useState<ApiResult | null>(null);
  const [searchError, setSearchError] = useState("");
  const [imageSize, setImageSize] = useState("800");
  const [imageResult, setImageResult] = useState<ApiResult | null>(null);
  const [imageError, setImageError] = useState("");
  const [mail, setMail] = useState({ to: "", subject: "", body: "" });
  const [mailResult, setMailResult] = useState<ApiResult | null>(null);
  const [mailError, setMailError] = useState("");

  async function search(event: FormEvent) {
    event.preventDefault(); setSearchError(""); setSearchResult(null);
    try { setSearchResult(await readResult(await fetch(`/api/search?q=${encodeURIComponent(query)}&limit=5`))); }
    catch (error) { setSearchError(error instanceof Error ? error.message : "请求失败"); }
  }

  async function resize(event: FormEvent<HTMLFormElement>) {
    event.preventDefault(); setImageError(""); setImageResult(null);
    const file = new FormData(event.currentTarget).get("image");
    if (!(file instanceof File) || file.size === 0) { setImageError("请选择 PNG 或 JPEG 图片"); return; }
    try {
      const response = await fetch(`/api/resize?size=${encodeURIComponent(imageSize)}`, { method: "POST", headers: { "Content-Type": file.type }, body: file });
      setImageResult(await readResult(response));
    } catch (error) { setImageError(error instanceof Error ? error.message : "请求失败"); }
  }

  async function composeEmail(event: FormEvent) {
    event.preventDefault(); setMailError(""); setMailResult(null);
    try {
      const response = await fetch("/api/email", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(mail) });
      setMailResult(await readResult(response));
    } catch (error) { setMailError(error instanceof Error ? error.message : "请求失败"); }
  }

  return <section className="px-4 py-10 md:px-8 md:py-16"><div className="mx-auto w-full max-w-[1440px] space-y-8">
    <div className="flex flex-wrap items-end justify-between gap-4"><div className="space-y-3"><p className="text-sm font-bold uppercase tracking-widest text-primary">/api</p><h1 className="text-4xl font-black tracking-tight md:text-6xl">Agent API</h1><p className="max-w-3xl text-lg text-muted-foreground">给 Agent 使用的免费工具接口。默认不需要账号，返回统一 JSON。邮件接口默认只生成草稿，不会自动发信。</p></div><Button variant="outline" asChild><a href="/api/openapi.json">查看 OpenAPI</a></Button></div>
    <div className="grid gap-6 lg:grid-cols-3">
      <Card><CardHeader><CardDescription>GET /api/search</CardDescription><CardTitle className="normal-case">信息检索</CardTitle></CardHeader><CardContent className="space-y-4"><p className="text-muted-foreground">在公共技能目录中按名称和简介搜索。多个关键词用空格分隔。</p><form onSubmit={search} className="space-y-3"><Input aria-label="搜索关键词" value={query} onChange={(event) => setQuery(event.target.value)} placeholder="例如 图片 设计" required /><Button type="submit">搜索</Button></form>{searchError && <p className="font-bold text-destructive">{searchError}</p>}{searchResult && <pre className="max-h-64 overflow-auto whitespace-pre-wrap break-all border-3 border-foreground bg-muted p-3 text-xs">{JSON.stringify(searchResult.data, null, 2)}</pre>}<Command label="Agent 调用" text={`curl '${siteOrigin}/api/search?q=图片%20设计'`} /></CardContent></Card>
      <Card><CardHeader><CardDescription>POST /api/resize</CardDescription><CardTitle className="normal-case">图片处理</CardTitle></CardHeader><CardContent className="space-y-4"><p className="text-muted-foreground">等比缩小 PNG 或 JPEG，最大 5 MiB。返回 PNG 的 Base64 数据。</p><form onSubmit={resize} className="space-y-3"><Input name="image" type="file" accept="image/png,image/jpeg" aria-label="选择图片" required /><Input value={imageSize} onChange={(event) => setImageSize(event.target.value)} type="number" min="1" max="1600" aria-label="最长边像素" /><Button type="submit">处理图片</Button></form>{imageError && <p className="font-bold text-destructive">{imageError}</p>}{imageResult && <pre className="max-h-32 overflow-auto whitespace-pre-wrap break-all border-3 border-foreground bg-muted p-3 text-xs">{JSON.stringify({ width: imageResult.data?.width, height: imageResult.data?.height }, null, 2)}</pre>}<Command label="Agent 调用" text={`curl -X POST --data-binary @image.jpg '${siteOrigin}/api/resize?size=800'`} /></CardContent></Card>
      <Card><CardHeader><CardDescription>POST /api/email</CardDescription><CardTitle className="normal-case">邮件草稿</CardTitle></CardHeader><CardContent className="space-y-4"><p className="text-muted-foreground">生成 mailto 草稿。站点未配置邮件投递时，接口不会发送邮件。</p><form onSubmit={composeEmail} className="space-y-3"><Input type="email" value={mail.to} onChange={(event) => setMail({ ...mail, to: event.target.value })} placeholder="收件人邮箱" required /><Input value={mail.subject} onChange={(event) => setMail({ ...mail, subject: event.target.value })} placeholder="邮件主题" required /><Textarea value={mail.body} onChange={(event) => setMail({ ...mail, body: event.target.value })} placeholder="邮件正文" required /><Button type="submit">生成草稿</Button></form>{mailError && <p className="font-bold text-destructive">{mailError}</p>}{mailResult && <pre className="max-h-32 overflow-auto whitespace-pre-wrap break-all border-3 border-foreground bg-muted p-3 text-xs">{JSON.stringify(mailResult.data, null, 2)}</pre>}<Command label="Agent 调用" text={`curl -X POST -H 'Content-Type: application/json' -d '{"to":"you@example.com","subject":"你好","body":"邮件正文"}' '${siteOrigin}/api/email'`} /></CardContent></Card>
    </div>
    <Card><CardHeader><CardTitle className="normal-case">给 Agent 的调用约定</CardTitle></CardHeader><CardContent className="grid gap-4 text-muted-foreground md:grid-cols-3"><p><strong className="text-foreground">统一响应</strong><br />成功时读取 <code>data</code>，失败时查看 <code>message</code>。接口返回 JSON。</p><p><strong className="text-foreground">图片限制</strong><br />单次最多 5 MiB，最多 1200 万像素。服务不会保存原图。</p><p><strong className="text-foreground">邮件安全</strong><br />默认仅生成草稿。真实投递需要平台配置并限制收件地址。</p></CardContent></Card>
  </div></section>;
}
