import { useEffect, useState } from "react";
import { App, Alert, Button, Card, Drawer, Input, Popconfirm, Space, Statistic, Table, Tabs, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { request } from "../lib/api";
import { errorText } from "../lib/public-skills";

type Metric = { Day: string; Kind: string; Name: string; Source: string; Count: number };
type Row = { name: string; downloads: number; status: string; source: string; last_download: string; observed_at: string; protected: boolean; offline_reason: string };
type Dashboard = { today: string; metrics: Metric[]; skills: Row[]; observation: { Since: string } };
type Page = { ID: number; Slug: string; Title: string; Body: string; Source: string; Reason: string; CreatedAt: string; CampaignID: number };
type Job = { Name: string; Paused: boolean; Requested: boolean };
type Run = { ID: number; Job: string; Status: string; Result: string; Started: string; Finished: string; Model: string; Rules: string; Tokens: number };
type Jobs = { jobs: Job[]; runs: Run[] };
const names: Record<string, string> = { skill: "Skill 收录", retire: "低效下架", geo: "GEO 发稿", ops: "运维巡检", daily: "飞书日报", weekly: "飞书周报" };
const date = (value: string) => value ? new Date(value).toLocaleString() : "—";
const post = (path: string, body: object) => request("/admin/" + path, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });

function useData<T>(path: string, interval = 0) {
  const [data, set] = useState<T>();
  const [error, fail] = useState("");
  const [version, change] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    const load = () => request<T>("/admin/" + path, { signal: controller.signal })
      .then(result => { set(result.data); fail(""); })
      .catch(e => { if (!controller.signal.aborted) fail(errorText(e)); });
    void load();
    const timer = interval ? window.setInterval(load, interval) : undefined;
    return () => { controller.abort(); window.clearInterval(timer); };
  }, [version, interval, path]);
  const refresh = () => change(v => v + 1);
  const heading = (title: string) => <>
    <div className="page-heading">
      <Typography.Title level={2}>{title}</Typography.Title>
      <Button onClick={refresh} icon={<ReloadOutlined />}>刷新</Button>
    </div>
    {error && <Alert type="error" message={error} />}
  </>;
  return { data, heading, refresh };
}

export function JobsPage() {
  const { data, heading, refresh } = useData<Jobs>("jobs", 15000);
  const { message } = App.useApp();
  async function control(name: string, action: string) {
    try { await post("jobs", { name, action }); refresh(); }
    catch (error) { message.error(errorText(error)); }
  }
  return <div className="admin-page">
    {heading("Agent 管理")}
    <Card title="定时任务" extra="暂停仅影响后续执行">
      <div className="job-grid">{data?.jobs.map(job => {
        const last = data.runs.find(run => run.Job === job.Name);
        const running = last?.Status === "running";
        return <Card size="small" key={job.Name} title={names[job.Name]}
          extra={<Tag color={job.Paused ? "default" : "blue"}>{job.Paused ? "已暂停" : running ? "运行中" : job.Requested ? "等待领取" : "已启用"}</Tag>}>
          <p>最近执行　{last ? date(last.Started) : "暂无记录"}</p>
          <Space>
            <Popconfirm title="立即安排一次真实执行？" onConfirm={() => control(job.Name, "run")} disabled={job.Paused || job.Requested || running}>
              <Button disabled={job.Paused || job.Requested || running}>执行一次</Button>
            </Popconfirm>
            <Button type="link" onClick={() => void control(job.Name, job.Paused ? "resume" : "pause")}>{job.Paused ? "启用" : "暂停"}</Button>
          </Space>
        </Card>;
      })}</div>
    </Card>
    <Card title="最近 100 次执行" style={{ marginTop: 16 }}>
      <Table<Run> rowKey="ID" scroll={{ x: 920 }} dataSource={data?.runs.slice(0, 100)} columns={[
        { title: "任务", dataIndex: "Job", render: key => names[key] },
        { title: "开始时间", dataIndex: "Started", render: date },
        { title: "状态", dataIndex: "Status", render: s => <Tag color={s === "ok" ? "green" : s === "failed" ? "red" : "blue"}>{s}</Tag> },
        { title: "耗时", render: (_, run) => run.Finished ? Math.ceil((Date.parse(run.Finished) - Date.parse(run.Started)) / 1000) + " 秒" : "—" },
        { title: "模型 / 规则版本", render: (_, run) => <>{run.Model}<br /><code>{run.Rules}</code></> },
        { title: "Token", dataIndex: "Tokens" },
        { title: "执行结果", dataIndex: "Result", width: "32%", render: value => <span style={{ whiteSpace: "pre-wrap" }}>{value}</span> },
      ]} />
    </Card>
  </div>;
}

export function WikiPage() {
  const { data, heading } = useData<Page[]>("wiki");
  const { message } = App.useApp();
  const [history, setHistory] = useState<Page[]>([]);
  const [citations, setCitations] = useState<Metric[]>([]);
  const [url, setURL] = useState("");
  async function recordCitation() {
    try {
      await post("wiki/citations", { slug: history[0].Slug, url });
      await open(history[0].Slug);
    } catch (error) { message.error(errorText(error)); }
  }
  async function open(slug: string) {
    try {
      const [pages, links] = await Promise.all([request<Page[]>("/admin/wiki?slug=" + slug), request<Metric[]>("/admin/wiki/citations?slug=" + slug)]);
      setHistory(pages.data);
      setCitations(links.data);
      setURL("");
    }
    catch (error) { message.error(errorText(error)); }
  }
  return <div className="admin-page">
    {heading("Wiki 管理")}
    <Card><Tabs items={["自站文章", "客户文章"].map((label, i) => ({
      key: label, label,
      children: <Table<Page> dataSource={data?.filter(p => !!p.CampaignID === !!i)} rowKey="ID" scroll={{ x: 740 }} columns={[
        { title: "标题", render: (_, page) => <a href={"/wiki/" + page.Slug} target="_blank" rel="noreferrer">{page.Title}</a> },
        { title: "更新原因", dataIndex: "Reason" },
        { title: "发布时间", dataIndex: "CreatedAt", render: date },
        { title: "版本", render: (_, page) => <Button onClick={() => void open(page.Slug)}>历史与引用</Button> },
      ]} />,
    }))} /></Card>
    <Drawer open={!!history.length} title="文章历史" width={680} onClose={() => setHistory([])}>
      <Card title="已人工核验的 AI 引用" style={{ marginBottom: 16 }}>
        {citations.map(link => <p key={link.Source}>{link.Day}　<a href={link.Source} rel="noreferrer" target="_blank">{link.Source}</a></p>)}
        <Space.Compact style={{width: "100%"}}>
          <Input value={url} placeholder="公开 HTTPS 引用凭证链接" onChange={event => setURL(event.target.value)} />
          <Button disabled={!url} onClick={() => void recordCitation()}>登记引用</Button>
        </Space.Compact>
      </Card>
      {history.map(page => <Card key={page.ID} title={date(page.CreatedAt)} style={{ marginBottom: 16 }}>
        <h3>{page.Title}</h3><p>{page.Reason}</p>
        {page.Source && <a href={page.Source} rel="noreferrer" target="_blank">查看来源</a>}
        <p style={{ whiteSpace: "pre-wrap" }}>{page.Body}</p>
      </Card>)}
    </Drawer>
  </div>;
}

export function OperationsPage() {
  const { data, heading } = useData<Dashboard>("operations");
  const [filter, setFilter] = useState("");
  if (!data) return <div className="admin-page">{heading("运营概览")}</div>;
  const counts = new Map<string, number>();
  const sum = (key: string) => counts.get(key) ?? 0;
  const add = (key: string, n: number) => counts.set(key, sum(key) + n);
  const days = Array.from({ length: 60 }, (_, i) => new Date(Date.parse(data.today) - (59 - i) * 86400000).toISOString().slice(0, 10));
  const pages = new Set<string>();
  const refs = new Set<string>();
  for (const m of data.metrics) {
    if (m.Day < days[0]) continue;
    add(m.Kind, m.Count);
    add(m.Kind + "/" + m.Name, m.Count);
    if (m.Kind === "download") {
      add(m.Day, m.Count);
      for (const period of [7, 30, 60]) if (m.Day >= days[60 - period]) add(period + "/" + m.Name, m.Count);
    }
    if (m.Kind === "wiki" || m.Kind === "crawler" || m.Kind === "citation") pages.add(m.Name);
    if (m.Source && m.Kind === "wiki") { refs.add(m.Source); add("ref/" + m.Source, m.Count); }
  }
  const max = Math.max(1, ...days.slice(-30).map(sum));
  const active = data.skills.filter(s => s.status === "published");
  const sources = new Set<string>();
  for (const row of data.skills) {
    const source = row.source || "手动收录";
    sources.add(source);
    add("source/" + source, sum("60/" + row.name));
  }
  return <div className="admin-page">
    {heading("运营概览")}
    <div className="job-grid">
      {[["在线 Skill", active.length], ["今日下载", sum(data.today)], ["60 天下载", sum("download")], ["60 天 Wiki 访问", sum("wiki")]].map(([title, value]) =>
        <Card key={title}><Statistic title={title} value={value} /></Card>)}
    </div>
    <Card style={{ marginBlock: 16 }} title="近 30 天下载趋势" extra="北京时间">
      <div className="download-trend">{days.slice(-30).map(day =>
        <div key={day} title={day + " · " + sum(day) + " 次下载"} style={{ height: Math.max(1, sum(day) * 100 / max) + "%" }} />
      )}</div>
      <div style={{ display: "flex", justifyContent: "space-between" }}><span>{days[30]}</span><span>{data.today}</span></div>
    </Card>
    <Card><Tabs items={[
      { key: "skills", label: "Skill 表现", children: <>
        <Typography.Paragraph type="secondary">下载按公开 ZIP 请求计数，非安装人数。连续统计始于 {date(data.observation.Since)}，下架按完整自然日判断。</Typography.Paragraph>
        <Input.Search allowClear placeholder="搜索 Skill" style={{ maxWidth: 320, marginBottom: 16 }} onSearch={setFilter} />
        <Table<Row> rowKey="name" scroll={{ x: 1200 }} dataSource={data.skills.filter(s => s.name.includes(filter))} columns={[
          { title: "Skill", dataIndex: "name" },
          { title: "累计下载", dataIndex: "downloads", sorter: (a,b) => a.downloads - b.downloads },
          ...[7, 30, 60].map(n => ({ title: n + " 天下载", render: (_: unknown, row: Row) => sum(n + "/" + row.name), sorter: (a: Row,b: Row) => sum(n + "/" + a.name) - sum(n + "/" + b.name) })),
          { title: "60 天访问 / 复制", render: (_, s) => sum("view/" + s.name) + " / " + sum("intent/" + s.name) },
          { title: "最近下载", dataIndex: "last_download", render: date },
          { title: "观察起点", render: (_, s) => date(s.observed_at > data.observation.Since ? s.observed_at : data.observation.Since) },
          { title: "状态", render: (_, s) => s.offline_reason || (s.protected ? "已保护" : "观察中") },
        ]} />
      </> },
      { key: "sources", label: "收录来源", children: <Table rowKey="source" dataSource={[...sources].map(source => ({source, downloads: sum("source/" + source)}))} columns={[
        { title: "来源", dataIndex: "source" }, { title: "60 天下载", dataIndex: "downloads", sorter: (a,b) => a.downloads-b.downloads },
      ]} /> },
      { key: "wiki", label: "Wiki 表现", children: <Table rowKey="slug" dataSource={[...pages].map(slug => ({slug}))} columns={[
        { title: "文章", render: (_, p) => <a href={"/wiki/" + p.slug}>{p.slug}</a> },
        { title: "60 天访问", render: (_, p) => sum("wiki/" + p.slug) },
        { title: "AI 爬虫请求", render: (_, p) => sum("crawler/" + p.slug) },
        { title: "已核验引用", render: (_, p) => sum("citation/" + p.slug) },
      ]} /> },
      { key: "refs", label: "外部引荐", children: <Table rowKey="ref" dataSource={[...refs].map(ref => ({ref}))} columns={[
        { title: "来源域名", dataIndex: "ref" }, { title: "60 天访问", render: (_, p) => sum("ref/" + p.ref) },
      ]} /> },
    ]} /></Card>
  </div>;
}
