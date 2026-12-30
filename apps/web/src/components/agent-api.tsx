import { useState } from "react";
import { ArrowLeft, ArrowRight, Check, Copy, Search } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { siteOrigin } from "@/catalog";
import { copyDocument, docSections, endpoints } from "./agent-docs";
import { ApiTrial } from "./api-trial";

export function Command({ label, text }: { label: string; text: string }) {
  return <div><p className="mb-2 text-sm font-bold">{label}</p><pre className="overflow-x-auto whitespace-pre-wrap break-all border-3 border-foreground bg-muted p-3 font-mono text-sm">{text}</pre></div>;
}

export function AgentAPI() {
  const [query, setQuery] = useState("");
  const terms = query.trim().toLowerCase().split(/\s+/);
  const matches = endpoints.filter(api => {
    const text = `${api.title} ${api.method} /api/${api.id} ${api.summary}`.toLowerCase();
    return terms.every(term => text.includes(term));
  });

  return (
    <section className="pt-6 pb-10 md:pt-8">
      <div className="site-container space-y-5">
        <div className="space-y-2">
          <p className="text-sm font-bold uppercase tracking-widest text-primary">/api</p>
          <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
            <h1 className="text-3xl font-black tracking-tight md:text-5xl">Agent API</h1>
            <div role="search" className="relative md:w-96">
              <Search className="absolute top-3 left-3 size-5" aria-hidden />
              <Input type="search" className="bg-card pl-10" aria-label="搜索 API" placeholder="搜索接口名称、路径或功能" value={query} onChange={event => setQuery(event.target.value)} />
            </div>
          </div>
          <p className="text-muted-foreground">选择接口查看接入文档。登录后可在线试用。</p>
        </div>
        <div className="grid gap-4">
          {matches.map(api => (
            <Card key={api.id}>
              <CardContent className="flex flex-col items-start gap-5 p-5 md:flex-row md:items-center md:justify-between md:p-6">
                <div className="space-y-3">
                  <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
                    <CardTitle className="normal-case leading-snug">{api.title}</CardTitle>
                    <code className="border-2 border-foreground bg-background px-2 py-0.5 text-xs font-bold">{api.method} /api/{api.id}</code>
                  </div>
                  <p className="text-sm leading-relaxed text-muted-foreground">{api.summary}</p>
                </div>
                <Button size="sm" asChild>
                  <a href={`/api/docs?id=${api.id}`} aria-label={`查看${api.title}文档`}>查看文档 <ArrowRight /></a>
                </Button>
              </CardContent>
            </Card>
          ))}
          {!matches.length && <p role="status" className="border-3 border-foreground bg-muted p-6">没有找到匹配的接口，请更换关键词。</p>}
        </div>
      </div>
    </section>
  );
}

export function ApiDocs() {
  const id = new URLSearchParams(window.location.search).get("id") ?? endpoints[0].id;
  const api = endpoints.find(item => item.id === id);
  const [copyState, setCopyState] = useState<"idle" | "copied" | "failed">("idle");

  return (
    <section className="pt-6 pb-10 [overflow-wrap:anywhere] md:pt-8">
      <div className="site-container space-y-6">
        <div className="space-y-3">
          <div className="flex items-center justify-between text-sm font-bold">
            <a href="/api" className="inline-flex items-center gap-2 hover:underline"><ArrowLeft className="size-4" />API 目录</a>
            {api && <a className="underline underline-offset-4 lg:hidden" href="#trial">在线试用</a>}
          </div>
          <h1 className="text-3xl font-black tracking-tight md:text-5xl">API 接入文档</h1>
        </div>
        <nav aria-label="选择接口" className="flex flex-wrap gap-3">
          {endpoints.map(item => (
            <Button key={item.id} size="sm" variant={item === api ? "default" : "outline"} asChild>
              <a href={`/api/docs?id=${item.id}`} aria-current={item === api ? "page" : undefined}>{item.title}</a>
            </Button>
          ))}
        </nav>
        {!api ? <p>接口不存在，请重新选择。</p> : (
          <div className="grid grid-cols-1 items-start gap-6 lg:grid-cols-[minmax(0,2fr)_minmax(320px,1fr)]">
            <Card>
              <CardContent className="space-y-5 p-5 md:p-6">
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <h2 className="text-2xl font-black">{api.title}</h2>
                  <Button size="sm" onClick={async () => {
                    try {
                      await copyDocument(api);
                      setCopyState("copied");
                    } catch {
                      setCopyState("failed");
                    }
                  }}>
                    {copyState === "copied" ? <><Check />已复制</> : <><Copy />复制接入文档</>}
                  </Button>
                </div>
                {copyState === "failed" && <p role="alert" className="text-destructive">复制失败，请允许浏览器访问剪贴板后重试。</p>}
                <code className="block font-bold">{api.method} {siteOrigin}/api/{api.id}</code>
                <p className="text-muted-foreground">{api.summary}</p>
                {docSections(api).map(({ title, text, code, params }) => (
                  <section key={title} className="space-y-2 border-t-2 border-foreground pt-4 text-sm leading-relaxed">
                    <h3 className="text-base font-bold">{title}</h3>
                    {text && <p>{text}</p>}
                    {code && <pre className="whitespace-pre-wrap bg-muted p-3">{code}</pre>}
                    {params && <dl className="grid grid-cols-[auto_1fr] gap-x-5 gap-y-2">
                      {params.map(([name, detail]) => (
                        <div key={name} className="contents"><dt className="font-mono font-bold">{name}</dt><dd>{detail}</dd></div>
                      ))}
                    </dl>}
                  </section>
                ))}
              </CardContent>
            </Card>
            <ApiTrial api={api} />
          </div>
        )}
      </div>
    </section>
  );
}
