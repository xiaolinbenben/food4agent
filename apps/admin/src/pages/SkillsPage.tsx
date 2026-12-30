import { useCallback, useEffect, useMemo, useState } from "react";
import {
  App,
  Button,
  Card,
  Drawer,
  Input,
  Popconfirm,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
  Tree,
  Typography,
} from "antd";
import type { TreeDataNode } from "antd";
import { CloudUploadOutlined, PlusOutlined, ReloadOutlined } from "@ant-design/icons";
import { request } from "../lib/api";
import {
  change,
  downloadURL,
  errorText,
  root,
  skillURL,
  type Category,
  type Detail,
  type Skill,
  type SkillList,
  type Version,
} from "../lib/public-skills";
import { BatchImport, SkillUpload } from "./SkillUpload";

function status(item: Skill) {
  return (
    <Space size={2} wrap>
      {item.status === "published" ? <Tag color="green">已发布</Tag> : item.status === "offline" ? <Tag>{item.offline_reason}</Tag> : <Tag>草稿</Tag>}
      {item.dirty && item.status === "published" && <Tag color="gold">有草稿</Tag>}
    </Space>
  );
}

function treeNodes(files: Detail["files"]) {
  const root: TreeDataNode[] = [];
  const directories = new Map<string, TreeDataNode[]>();
  for (const file of files) {
    let parent = root;
    let prefix = "";
    const parts = file.path.split("/");
    for (const dir of parts.slice(0, -1)) {
      prefix += dir + "/";
      if (!directories.has(prefix)) {
        const children: TreeDataNode[] = [];
        parent.push({ key: prefix, title: dir, children, selectable: false });
        directories.set(prefix, children);
      }
      parent = directories.get(prefix)!;
    }
    parent.push({ key: file.path, title: parts.at(-1) + " · " + file.size + " B", isLeaf: true });
  }
  return root;
}
function Files({ item }: { item: Detail }) {
  const [path, setPath] = useState("SKILL.md");
  const [text, setText] = useState("");
  const nodes = useMemo(() => treeNodes(item.files), [item.files]);
  useEffect(() => {
    setText("正在读取…");
    if ((item.files.find((f) => f.path === path)?.size ?? 0) > 1024 * 1024) {
      setText("文件超过 1 MiB，请下载后查看。");
      return;
    }
    const abort = new AbortController();
    fetch("/backend-api" + skillURL(item.name) + "/file?path=" + encodeURIComponent(path), { signal: abort.signal })
      .then(async (res) => {
        if (!res.ok) throw new Error();
        const data = await res.text();
        setText(data.includes("\0") || data.includes("�") ? "二进制文件，请下载后查看。" : data);
      })
      .catch(() => {
        if (!abort.signal.aborted) setText("无法读取文件");
      });
    return () => abort.abort();
  }, [item, path]);
  return (
    <div className="skill-stack">
      <Tree
        treeData={nodes}
        selectedKeys={[path]}
        onSelect={(keys) => {
          if (keys.length) setPath(String(keys[0]));
        }}
        height={220}
        blockNode
      />
      <Typography.Text strong>{path}</Typography.Text>
      <pre className="skill-preview">{text}</pre>
    </div>
  );
}

function SkillDrawer({
  name,
  categories,
  onClose,
  onChange,
  onUpload,
}: {
  name: string;
  categories: Category[];
  onClose: () => void;
  onChange: () => void;
  onUpload: (name: string, category: string) => void;
}) {
  const { message } = App.useApp();
  const [item, setItem] = useState<Detail>();
  const [versions, setVersions] = useState<Version[]>([]);
  const [summary, setSummary] = useState("");
  const [category, setCategory] = useState("");
  const [busy, setBusy] = useState(false);
  const load = useCallback(async () => {
    const [detail, history] = await Promise.all([
      request<Detail>(skillURL(name)),
      request<Version[]>(skillURL(name) + "/versions"),
    ]);
    setItem(detail.data);
    setSummary(detail.data.summary);
    setCategory(detail.data.categoryId);
    setVersions(history.data);
  }, [name]);
  useEffect(() => {
    load().catch((e) => message.error(errorText(e)));
  }, [load, message]);
  async function act(action: string, body: object = {}) {
    setBusy(true);
    try {
      await change(name, action, body);
      onChange();
      await load();
      message.success("操作已保存");
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  const modified = item && (summary !== item.summary || category !== item.categoryId);
  return (
    <Drawer
      open
      title={name}
      onClose={onClose}
      width={750}
      loading={!item}
      extra={<Button href={downloadURL(name)}>下载当前文件</Button>}
    >
      {item && (
        <div className="skill-stack">
          <Space wrap>
            {status(item)}
            <Typography.Text code>{item.version}</Typography.Text>
            {item.file_count} 个文件 · {(item.size_bytes / 1024).toFixed(1)} KiB
          </Space>
          <Typography.Text copyable>{"https://food4agent.com/skills/" + name}</Typography.Text>
          <Tabs
            items={[
              {
                key: "info",
                label: "编辑与发布",
                children: (
                  <div className="skill-stack">
                    <label htmlFor="skill-category">主分类</label>
                    <Select
                      id="skill-category"
                      value={category}
                      onChange={setCategory}
                      options={categories.map((c) => ({ value: c.id, label: c.label }))}
                    />
                    <label htmlFor="skill-summary">展示简介</label>
                    <Input.TextArea
                      id="skill-summary"
                      value={summary}
                      onChange={(e) => setSummary(e.target.value)}
                      autoSize={{ minRows: 4, maxRows: 10 }}
                    />
                    <Space wrap>
                      <Button
                        disabled={!modified || !summary.trim() || busy}
                        onClick={() => act("update", { summary, categoryId: category })}
                      >
                        保存草稿
                      </Button>
                      <Button disabled={modified || busy} onClick={() => onUpload(name, category)}>
                        替换文件
                      </Button>
                      <Popconfirm
                        title="发布当前内容？"
                        description="公开列表、搜索与安装包将使用此版本。"
                        onConfirm={() => act("publish")}
                        okText="发布"
                        cancelText="取消"
                      >
                        <Button type="primary" disabled={modified || busy || (item.status === "published" && !item.dirty)}>
                          发布
                        </Button>
                      </Popconfirm>
                    </Space>
                    {item.dirty && (
                      <Card title="待发布变更" size="small">
                        {item.current && item.current.categoryId !== item.categoryId && (
                          <p>原分类 · {categories.find((c) => c.id === item.current?.categoryId)?.label}</p>
                        )}
                        {item.current && item.current.summary !== item.summary && (
                          <p>原简介 · {item.current.summary}</p>
                        )}
                        {item.changes?.length
                          ? item.changes.map((c) => (
                              <div key={c.path}>
                                <Tag>{c.status}</Tag>
                                {c.path}
                              </div>
                            ))
                          : "文件内容无变化"}
                      </Card>
                    )}
                  </div>
                ),
              },
              { key: "files", label: "文件预览", children: <Files item={item} /> },
              {
                key: "versions",
                label: "历史版本 (" + versions.length + ")",
                children: (
                  <Table<Version>
                    dataSource={versions}
                    rowKey="id"
                    pagination={false}
                    columns={[
                      {
                        title: "版本",
                        render: (_, v) => (
                          <>
                            <Typography.Text code>{v.version}</Typography.Text>
                            {v.id === item.current_id && <Tag color="green">当前</Tag>}
                            <div>{new Date(v.published_at).toLocaleString()}</div>
                          </>
                        ),
                      },
                      { title: "简介", dataIndex: "summary", ellipsis: true },
                      {
                        title: "操作",
                        width: 155,
                        render: (_, v) => (
                          <Space>
                            <a href={downloadURL(name, v.id)}>下载</a>

                          </Space>
                        ),
                      },
                    ]}
                  />
                ),
              },
            ]}
          />
        </div>
      )}
    </Drawer>
  );
}

export default function SkillsPage() {
  const { message } = App.useApp();
  const [data, setData] = useState<SkillList>();
  const [params, setParams] = useState({ q: "", status: "", category: "", page: 1, page_size: 20 });
  const [reload, setReload] = useState(0);
  const [loading, setLoading] = useState(false);
  const [editor, setEditor] = useState("");
  const [upload, setUpload] = useState<{ name: string; category?: string }>();
  const [batch, setBatch] = useState(false);
  function refresh() {
    setReload((i) => i + 1);
  }
  async function manage(item: Skill, action: string) {
    try {
      await change(item.name, "manage", { action });
      refresh();
    } catch (e) {
      message.error(errorText(e));
    }
  }
  function filter(next: Partial<typeof params>) {
    setParams((prev) => ({ ...prev, page: 1, ...next }));
  }
  useEffect(() => {
    const abort = new AbortController();
    setLoading(true);
    const query = new URLSearchParams({ ...params, page: String(params.page), page_size: String(params.page_size) });
    request<SkillList>(root + "?" + query, { signal: abort.signal })
      .then((result) => {
        if (result.data.total && !result.data.items.length && params.page > 1) {
          filter({ page: params.page - 1 });
          return;
        }
        setData(result.data);
      })
      .catch((e) => {
        if (!abort.signal.aborted) message.error(errorText(e));
      })
      .finally(() => {
        if (!abort.signal.aborted) setLoading(false);
      });
    return () => abort.abort();
  }, [params, reload, message]);
  const categories = data?.categories ?? [];
  return (
    <div className="admin-page">
      <div className="page-heading">
        <div>
          <Typography.Text className="eyebrow">CONTROL CENTER / SKILLS</Typography.Text>
          <Typography.Title level={2}>Skill 管理</Typography.Title>
          <Typography.Text type="secondary">管理平台收录的公共技能，上传后预览并发布。</Typography.Text>
        </div>
        <Space wrap>
          <Button icon={<ReloadOutlined />} onClick={refresh}>
            刷新
          </Button>
          <Button icon={<CloudUploadOutlined />} onClick={() => setBatch(true)}>
            批量导入
          </Button>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setUpload({ name: "" })}>
            上传 Skill
          </Button>
        </Space>
      </div>
      <Card>
        <Space wrap className="skill-filters">
          <Input.Search
            placeholder="搜索名称或简介"
            allowClear
            onSearch={(q) => filter({ q })}
            style={{ width: 260 }}
          />
          <Select
            aria-label="分类"
            style={{ width: 165 }}
            value={params.category}
            onChange={(category) => filter({ category })}
            options={[{ value: "", label: "全部分类" }, ...categories.map((c) => ({ value: c.id, label: c.label }))]}
          />
          <Select
            aria-label="状态"
            style={{ width: 130 }}
            value={params.status}
            onChange={(status) => filter({ status })}
            options={[
              ["", "全部状态"],
              ["published", "已发布"],
              ["draft", "草稿"],
              ["offline", "已下架"],
            ].map(([value, label]) => ({ value, label }))}
          />
        </Space>
        <Table<Skill>
          loading={loading}
          dataSource={data?.items ?? []}
          rowKey="name"
          scroll={{ x: 1320 }}
          pagination={{
            current: params.page,
            pageSize: params.page_size,
            total: data?.total,
            showTotal: (n) => "共 " + n + " 个",
            onChange: (page, page_size) => filter({ page, page_size }),
          }}
          columns={[
            {
              title: "名称 / 简介",
              key: "name",
              width: "30%",
              render: (_, item) => (
                <>
                  <Typography.Text strong>{item.name}</Typography.Text>
                  <Typography.Paragraph
                    type="secondary"
                    ellipsis={{ rows: 2, tooltip: item.summary }}
                    style={{ margin: 0 }}
                  >
                    {item.summary}
                  </Typography.Paragraph>
                </>
              ),
            },
            { title: "分类", dataIndex: "categoryId", render: (id) => categories.find((c) => c.id === id)?.label },
            { title: "版本", dataIndex: "version", render: (v) => <Typography.Text code>{v}</Typography.Text> },
            { title: "下载", dataIndex: "downloads" },
            { title: "来源", render: (_, item) => item.source ? <a href={item.source} target="_blank" rel="noreferrer">{item.license} · {item.revision.slice(0, 7)}</a> : "手动" },
            { title: "状态", render: (_, item) => status(item) },
            { title: "更新时间", dataIndex: "updated_at", render: (t) => new Date(t).toLocaleString() },
            {
              title: "操作",
              width: 210,
              render: (_, item) => (
                <Space wrap size={4}>
                  {item.status !== "offline" && <Button size="small" type="link" onClick={() => setEditor(item.name)}>查看与编辑</Button>}
                  {item.status === "published" && <>
                    <Button size="small" onClick={() => void manage(item, item.protected ? "unprotect" : "protect")}>{item.protected ? "取消保护" : "保护"}</Button>
                    <Popconfirm title="下架后将无法访问和安装，确认下架？" onConfirm={() => manage(item, "offline")}>
                      <Button size="small" danger disabled={item.dirty}>下架</Button>
                    </Popconfirm>
                  </>}
                  {item.status === "offline" && <Button size="small" onClick={() => void manage(item, "restore")}>恢复发布</Button>}
                </Space>
              ),
            },
          ]}
        />
      </Card>
      {editor && !upload && (
        <SkillDrawer
          key={editor}
          name={editor}
          categories={categories}
          onClose={() => setEditor("")}
          onChange={refresh}
          onUpload={(name, category) => setUpload({ name, category })}
        />
      )}
      {upload && (
        <SkillUpload
          name={upload.name}
          initial={upload.category}
          categories={categories}
          onClose={() => setUpload(undefined)}
          onSaved={(name) => {
            setUpload(undefined);
            setEditor(name);
            refresh();
          }}
        />
      )}
      {batch && (
        <BatchImport
          onClose={() => {
            setBatch(false);
            refresh();
          }}
        />
      )}
    </div>
  );
}
