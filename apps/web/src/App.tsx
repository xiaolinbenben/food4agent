import { useEffect, useState } from "react";
import { Search, X } from "lucide-react";
import { AgentAPI, ApiDocs, Command } from "@/components/agent-api";
import { SkillCategoryNav, catalogHref } from "@/components/skill-category-nav";
import { SkillCopyButton } from "@/components/skill-copy-button";
import { SkillView } from "@/components/skill-view";
import { Button } from "@/components/ui/button";
import { badgeVariants } from "@/components/ui/badge";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { FAQAccordion } from "@/components/blocks/faq-section";
import { FooterSimple } from "@/components/blocks/footer-section";
import { HeroCentered } from "@/components/blocks/hero-section";
import { BrandLogo, SiteHeader, siteNavLinks } from "@/components/brand-logo";
import { CatalogContext, useCatalog, repoUrl, siteOrigin, siteSkillUrl, type Catalog, type SkillEntry } from "@/catalog";
import { ConsoleApp } from "@/console/ConsoleApp";
import { parseConsolePath } from "@/console/paths";
import { accountHomeHref, followAccountHome, useSession } from "@/console/session";
import GeoApp from "@/geo/GeoApp";

function currentPath() {
  const path = window.location.pathname.replace(/\/+$/, "");
  return path || "/";
}

function skillNameFromPath(path: string) {
  const prefix = "/skills/";
  if (!path.startsWith(prefix)) return "";
  const name = path.slice(prefix.length);
  if (!name || name.includes("/")) return "";
  return decodeURIComponent(name);
}

export default function App() {
  if (currentPath() === "/geo" || currentPath().startsWith("/geo/")) return <GeoApp />;
  const consoleRoute = parseConsolePath(currentPath());
  if (consoleRoute) return <ConsoleApp route={consoleRoute} />;
  if (currentPath() === "/api" || currentPath() === "/api/docs") return <PublicSite />;
  return <CatalogSite />;
}

function CatalogSite() {
  const path = currentPath();
  const requiresCatalog = path === "/skills" || Boolean(skillNameFromPath(path));
  const [catalog, setCatalog] = useState<Catalog>();
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!requiresCatalog) return;
    const abort = new AbortController();
    const params = new URLSearchParams();
    if (path === "/skills") {
      params.set("page", String(requestedPage()));
      params.set("size", String(catalogPageSize));
      const search = new URLSearchParams(window.location.search);
      for (const key of ["category", "q"]) {
        const value = search.get(key);
        if (value) params.set(key, value);
      }
    } else {
      params.set("name", skillNameFromPath(path));
    }
    fetch(`/registry/skills.json?${params}`, { signal: abort.signal })
      .then(async response => {
        if (!response.ok) throw new Error();
        const data = await response.json();
        if (!Array.isArray(data.skills) || !Array.isArray(data.categories)) throw new Error();
        setCatalog({
          skills: data.skills,
          categories: data.categories,
          pagination: data.pagination ? {
            page: Number(data.pagination.page),
            pageSize: Number(data.pagination.page_size),
            pageCount: Number(data.pagination.page_count),
            total: Number(data.pagination.total),
          } : undefined,
        });
      })
      .catch(() => { if (!abort.signal.aborted) setFailed(true); });
    return () => abort.abort();
  }, [path, requiresCatalog]);
  if (!requiresCatalog) return <PublicSite />;
  if (!catalog) return <><SiteHeader /><main className="site-container py-8" role="status">{failed ? <>公共技能暂时无法加载。<a className="underline" href={window.location.href}>重试</a></> : "正在加载技能…"}</main></>;
  return <CatalogContext.Provider value={catalog}><PublicSite /></CatalogContext.Provider>;
}

function PublicSite() {
  const { skills } = useCatalog();
  const path = currentPath();
  const skillName = skillNameFromPath(path);
  const skill = skills.find((item) => item.name === skillName) ?? null;

  useEffect(() => {
    const titles: Record<string, string> = {
      "/": "food4agent · AI Agent 资源平台",
      "/skills": "food4agent · 全部技能",
      "/api": "food4agent · Agent API",
      "/api/docs": "food4agent · API 接入文档",
    };
    document.title = skill ? `food4agent · ${skill.name}` : (titles[path] ?? "food4agent");
  }, [path, skill]);

  const known = path === "/" || path === "/api" || path === "/api/docs" || path === "/skills" || skill !== null;

  return (
    <div className="min-h-screen bg-background text-foreground">
      <SiteHeader />
      <main>
        {path === "/" && <Home />}
        {path === "/skills" && <SkillCatalog />}
        {path === "/api" && <AgentAPI />}
        {path === "/api/docs" && <ApiDocs />}
        {skill && <SkillPage skill={skill} />}
        {!known && <Missing />}
      </main>
    </div>
  );
}

function Home() {
  const session = useSession();
  const homeHref = accountHomeHref(session);
  const openHome = (event: { preventDefault(): void }) => followAccountHome(event, session);
  return (
    <>
      <HeroCentered
        title="AI Agent"
        titleHighlight="资源平台"
        description="查找和托管技能，查阅 Wiki，调用 Agent API。"
      />

      <section className="pb-8">
        <div className="site-container grid gap-6 md:grid-cols-2 xl:grid-cols-4">
          <Card interactive>
            <a href="/skills" className="block h-full">
              <CardHeader>
                <CardDescription>/skills</CardDescription>
                <CardTitle>查找公共技能</CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-muted-foreground">按分类或关键词查找公共技能，复制命令即可安装。</p>
              </CardContent>
            </a>
          </Card>
          <Card interactive>
            <a href={homeHref} className="block h-full" onClick={openHome}>
              <CardHeader>
                <CardDescription>/你的 ID</CardDescription>
                <CardTitle>个人技能托管</CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-muted-foreground">可公开或私有。先存草稿再发布，保留最近 10 个版本。</p>
              </CardContent>
            </a>
          </Card>
          <Card interactive>
            <a href="/api" className="block h-full">
              <CardHeader>
                <CardDescription>/api</CardDescription>
                <CardTitle className="normal-case">智能体能力扩展接口</CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-muted-foreground">查找公共技能检索、图片缩放和邮件草稿接口，复制单个接口的接入文档。</p>
              </CardContent>
            </a>
          </Card>
          <Card interactive>
            <a href="/geo" className="block h-full">
              <CardHeader>
                <CardDescription>/geo</CardDescription>
                <CardTitle className="normal-case">GEO 内容收录</CardTitle>
              </CardHeader>
              <CardContent>
                <p className="text-muted-foreground">提交产品链接或产品信息，查看 GEO 案例，跟踪 AI 查看和引用次数。</p>
              </CardContent>
            </a>
          </Card>
        </div>
      </section>

      <FAQAccordion
        title="常见问题"
        className="pt-8"
        items={[
          {
            question: "公共技能、个人公开技能和私有技能分别怎么安装？",
            answer: (
              <div className="space-y-4">
                <p>在目标项目目录运行安装命令。也可以把技能详情页的安装地址发给 Agent，请它帮你安装。</p>
                <Command label="公共技能 · 以 hello-world 为例" text={`npx skills add ${siteSkillUrl("hello-world")}`} />
                <Command label="个人公开技能" text={`npx skills add ${siteOrigin}/<user-id>/skills/<name>`} />
                <Command label="私有技能" text={`npx skills add ${siteOrigin}/<user-id>/skills/<name>/g/<token>`} />
                <p>把尖括号和里面的文字一起替换成用户 ID、技能名和账号令牌。私有链接只交给可信的 Agent。</p>
              </div>
            ),
          },
          {
            question: "私有技能链接返回 404，怎么恢复访问？",
            answer: <>先核对用户 ID 和技能名，再到「我的主页 → 令牌」确认是否重置过令牌。重置后旧链接立即失效，请从技能详情页重新复制。若链接泄露，请马上重置令牌，并更新所有私有技能的安装链接。</>,
          },
          {
            question: "我保存了草稿，为什么别人装到的还是旧版？",
            answer: "保存草稿只会更新编辑区。进入技能编辑页，点击「发布版本」，核对改动后点击「完成发布」。已经安装过的用户需要先备份本地改动，再重新运行原安装命令。",
          },
          {
            question: "新版本有问题，怎么回到上一个版本？",
            answer: "在技能编辑页打开「查看历史版本」，找到可用的版本，点击「回滚到这个版本」。平台保留最近 10 个发布版本。回滚会切换当前发布版本，本地副本需要重新安装。",
          },
          {
            question: "怎么让 Agent 发现技能、接入免费接口？",
            answer: <>把<a href="/.well-known/agent-skills/index.json">公共技能索引</a>发给 Agent 即可发现技能。接入接口时，在 <a href="/api">API 目录</a>中搜索所需功能，打开<a href="/api/docs">接入文档</a>，复制该接口的完整说明发给 Agent。</>,
          },
        ]}
      />
      <FooterSimple
        logo={<BrandLogo />}
        links={[
          ...siteNavLinks.map((item) => item.label === "我的主页" ? { label: item.label, href: homeHref, onClick: openHome } : item),
          { label: "仓库", href: repoUrl },
        ]}
        copyright="food4agent · AI Agent 资源平台"
      />
    </>
  );
}

const catalogPageSize = 20;

function requestedPage() {
  const raw = new URLSearchParams(window.location.search).get("page");
  if (!raw || !/^[1-9]\d*$/.test(raw)) return 1;
  const page = Number(raw);
  return Number.isSafeInteger(page) ? page : 1;
}

function pageSlice<T>(items: readonly T[], requested: number) {
  const total = items.length;
  const pageCount = Math.max(1, Math.ceil(total / catalogPageSize));
  const page = Math.min(requested, pageCount);
  const start = (page - 1) * catalogPageSize;
  return { items: items.slice(start, start + catalogPageSize), page, pageCount, start, total };
}

function rangeLabel(total: number, start: number, count: number) {
  if (total === 0 || count === total) return `共 ${total} 个。`;
  return `共 ${total} 个，本页 ${start + 1}-${start + count}。`;
}

function CatalogPager({ pathname, page, pageCount, categoryId, query, className }: { pathname: string; page: number; pageCount: number; categoryId?: string; query?: string; className?: string }) {
  if (pageCount <= 1) return null;
  return (
    <nav aria-label="分页" className={`flex flex-wrap items-center justify-between gap-3 ${className ?? ""}`}>
      <p className="text-sm font-bold">
        {page} / {pageCount}
      </p>
      <div className="flex flex-wrap gap-3">
        {page > 1 ? (
          <Button variant="outline" asChild>
            <a href={catalogHref(pathname, page - 1, categoryId, query)}>上一页</a>
          </Button>
        ) : (
          <Button variant="outline" disabled>
            上一页
          </Button>
        )}
        {page < pageCount ? (
          <Button asChild>
            <a href={catalogHref(pathname, page + 1, categoryId, query)}>下一页</a>
          </Button>
        ) : (
          <Button disabled>下一页</Button>
        )}
      </div>
    </nav>
  );
}

function SkillCatalog() {
  const { skills, categories, pagination } = useCatalog();
  const categoryOptions = [
    { id: "", label: "全部", count: pagination?.total ?? skills.length },
    ...categories.map((category) => ({ ...category, count: category.count ?? 0 })),
  ];

  const params = new URLSearchParams(window.location.search);
  const requestedCategory = params.get("category");
  const query = (params.get("q") ?? "").trim();
  const category = categories.find((item) => item.id === requestedCategory);
  const invalidCategory = requestedCategory !== null && !category;
  const filtered = invalidCategory ? [] : skills;
  const slice = pagination ? {
    items: filtered,
    page: pagination.page,
    pageCount: pagination.pageCount,
    start: (pagination.page - 1) * pagination.pageSize,
    total: pagination.total,
  } : pageSlice(filtered, requestedPage());
  return (
    <section className="pt-6 pb-10 [overflow-wrap:anywhere] md:pt-8">
      <div className="site-container">
        <div className="mb-5 space-y-2">
          <p className="text-sm font-bold uppercase tracking-widest text-primary">/skills</p>
          <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between md:gap-8">
            <h1 className="min-w-0 text-3xl font-black tracking-tight md:text-5xl">{invalidCategory ? "分类不存在" : category?.label ?? "全部技能"}</h1>
            <form role="search" action="/skills" method="get" className="flex w-full shrink-0 gap-2 md:w-96">
              {requestedCategory !== null && <input type="hidden" name="category" value={requestedCategory} />}
              <input type="search" name="q" aria-label="搜索 Skill" placeholder="搜索名称或简介" defaultValue={query} className="h-11 min-w-0 flex-1 border-3 border-foreground bg-card px-3 text-sm shadow-[4px_4px_0px_hsl(var(--shadow-color))] outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2" />
              <Button type="submit" size="icon" className="shrink-0" aria-label="搜索"><Search /></Button>
              {query && <Button variant="outline" size="icon" className="shrink-0" asChild><a href={catalogHref("/skills", 1, requestedCategory ?? "")} aria-label="清除搜索"><X /></a></Button>}
            </form>
          </div>
          <p className="max-w-3xl text-muted-foreground">收录的公共技能。复制安装命令即可。自己的技能在个人主页。</p>
        </div>
        <SkillCategoryNav options={categoryOptions} pathname="/skills" selectedId={invalidCategory ? null : category?.id ?? ""} query={query} />
        {invalidCategory ? (
          <div className="space-y-4 border-3 border-foreground bg-muted p-6">
            <p>没有找到分类“{requestedCategory}”。请选择上方分类，或返回全部技能。</p>
            <Button asChild><a href="/skills">返回全部技能</a></Button>
          </div>
        ) : slice.total === 0 ? (
          <div className="border-3 border-foreground bg-muted p-6">
            <p>没有找到匹配的技能，请更换关键词或分类。</p>
          </div>
        ) : null}
        <div className="grid gap-4">
          {slice.items.map((skill) => (
            <SkillCard key={skill.name} skill={skill} query={query} />
          ))}
        </div>
        {!invalidCategory && (
          <div className="mt-8 flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
            <p className="text-sm font-bold">{rangeLabel(slice.total, slice.start, slice.items.length)}</p>
            <CatalogPager pathname="/skills" page={slice.page} pageCount={slice.pageCount} categoryId={category?.id} query={query} className="gap-4" />
          </div>
        )}
      </div>
    </section>
  );
}

function SkillCategoryLink({ categoryId, query = "" }: { categoryId: string; query?: string }) {
  const { categories } = useCatalog();
  const category = categories.find((item) => item.id === categoryId)!;
  return (
    <a href={catalogHref("/skills", 1, category.id, query)} className={badgeVariants({ variant: "outline" })}>
      {category.label}
    </a>
  );
}

function SkillPage({ skill }: { skill: SkillEntry }) {
  const { categories } = useCatalog();
  const [manifest, setManifest] = useState<{ version: string; files: { path: string; size: number }[] } | null | undefined>(undefined);
  useEffect(() => {
    let cancelled = false;
    fetch(`/registry/skills/${encodeURIComponent(skill.name)}/manifest.json`)
      .then((response) => response.ok ? response.json() : null)
      .then((data) => { if (!cancelled) setManifest(data); })
      .catch(() => { if (!cancelled) setManifest(null); });
    return () => { cancelled = true; };
  }, [skill.name]);
  const category = categories.find((item) => item.id === skill.categoryId);
  const root = `/registry/skills/${skill.name}`;
  return (
    <section className="py-16">
      <div className="site-container">
        <SkillView
          leading={<p className="text-sm font-bold uppercase tracking-widest text-primary"><a href="/skills">全部技能</a> · {skill.downloads.toLocaleString()} 次下载</p>}
          title={skill.name}
          category={category ? { href: catalogHref("/skills", 1, category.id), label: category.label } : undefined}
          description={skill.summary}
          installURL={siteSkillUrl(skill.name)}
          version={manifest?.version ?? ""}
          files={(manifest?.files ?? []).map((file) => ({ path: file.path, size: file.size, href: `${root}/${file.path.split("/").map(encodeURIComponent).join("/")}${file.path === "manifest.json" ? "?raw=1" : ""}` }))}
          filesStatus={manifest === undefined ? "loading" : manifest ? "ready" : "missing"}
          manifestHref={manifest ? `${root}/manifest.json` : undefined}
          emptyLabel="文件暂时读不到。"
        />
      </div>
    </section>
  );
}

function SkillCard({ skill, query }: { skill: SkillEntry; query: string }) {
  return (
    <Card id={skill.name}>
      <div className="flex flex-col gap-5 p-5 md:flex-row md:items-center md:justify-between md:p-6">
        <div className="min-w-0 space-y-3">
          <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
            <CardTitle className="min-w-0 normal-case leading-snug">
              <a href={`/skills/${skill.name}`} className="hover:underline">{skill.name}</a>
            </CardTitle>
            <SkillCategoryLink categoryId={skill.categoryId} query={query} />
            <span className="text-sm text-muted-foreground">{skill.downloads.toLocaleString()} 次下载</span>
          </div>
          <p className="line-clamp-2 text-sm leading-relaxed text-muted-foreground">{skill.summary}</p>
        </div>
        <SkillCopyButton size="sm" url={siteSkillUrl(skill.name)} />
      </div>
    </Card>
  );
}

function Missing() {
  return (
    <section className="py-20">
      <div className="site-container space-y-4">
        <h1 className="text-3xl font-black tracking-tight">没有这个页面</h1>
        <p className="text-muted-foreground">可以浏览公共技能或查阅 Wiki。</p>
        <div className="flex flex-wrap gap-3">
          <Button asChild>
            <a href="/skills">查看技能</a>
          </Button>
          <Button variant="outline" asChild>
            <a href="/wiki">查看 Wiki</a>
          </Button>
        </div>
      </div>
    </section>
  );
}
