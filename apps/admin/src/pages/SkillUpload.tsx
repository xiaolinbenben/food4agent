import { useRef, useState } from "react";
import { Alert, App, Button, Modal, Progress, Select, Space, Typography } from "antd";
import { FileZipOutlined, FolderOpenOutlined } from "@ant-design/icons";
import {
  errorText,
  folderFiles,
  readBatch,
  upload,
  type Category,
  type ImportItem,
  type Source,
} from "../lib/public-skills";

function Picker({
  folder,
  onFiles,
  disabled,
}: {
  folder: boolean;
  onFiles: (files: File[]) => void;
  disabled: boolean;
}) {
  const ref = useRef<HTMLInputElement>(null);
  return (
    <>
      <input
        hidden
        ref={ref}
        type="file"
        multiple={folder}
        {...(folder ? { webkitdirectory: "" } : { accept: ".zip" })}
        onChange={(e) => {
          const files = Array.from(e.target.files ?? []);
          e.target.value = "";
          if (files.length) onFiles(files);
        }}
      />
      <Button
        disabled={disabled}
        icon={folder ? <FolderOpenOutlined /> : <FileZipOutlined />}
        onClick={() => ref.current?.click()}
      >
        {folder ? "选择文件夹" : "选择 ZIP"}
      </Button>
    </>
  );
}

export function SkillUpload({
  name,
  categories,
  initial,
  onClose,
  onSaved,
}: {
  name: string;
  categories: Category[];
  initial?: string;
  onClose: () => void;
  onSaved: (name: string) => void;
}) {
  const [source, setSource] = useState<Source>();
  const [category, setCategory] = useState(initial);
  const [busy, setBusy] = useState(false);
  const { message } = App.useApp();
  async function save() {
    if (!category || !source) return;
    setBusy(true);
    try {
      const result = await upload(source, category, name);
      message.success("已保存为草稿");
      onSaved(result.data.name);
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  return (
    <Modal
      open
      title={name ? "替换文件 · " + name : "上传公共 Skill"}
      okText="保存草稿"
      cancelText="取消"
      confirmLoading={busy}
      onOk={save}
      okButtonProps={{ disabled: !source || !category }}
      onCancel={() => !busy && onClose()}
    >
      <div className="skill-stack">
        <Typography.Text type="secondary">
          选择单个含有 SKILL.md 的文件夹或 ZIP。名称和简介将从文件读取，发布前可修改简介。文件夹会跳过隐藏文件和
          node_modules。
        </Typography.Text>
        <Space>
          <Picker disabled={busy} folder={false} onFiles={(files) => setSource({ zip: files[0] })} />
          <Picker
            disabled={busy}
            folder
            onFiles={(files) => {
              try {
                const folder = folderFiles(files);
                if (!folder.has("SKILL.md")) throw new Error("文件夹根目录缺少 SKILL.md");
                setSource({ folder });
              } catch (e) {
                setSource(undefined);
                message.error(errorText(e));
              }
            }}
          />
        </Space>
        {source && (
          <Typography.Text>
            {"zip" in source
              ? source.zip.name
              : source.folder.get("SKILL.md")?.webkitRelativePath.split("/")[0] +
                " · " +
                source.folder.size +
                " 个文件"}
          </Typography.Text>
        )}
        <Select
          value={category}
          onChange={setCategory}
          placeholder="选择主分类"
          options={categories.map((c) => ({ label: c.label, value: c.id }))}
        />
      </div>
    </Modal>
  );
}

type Result = { name: string; status: "成功" | "跳过" | "失败"; error?: string };
type Batch = Awaited<ReturnType<typeof readBatch>>;
export function BatchImport({ onClose }: { onClose: () => void }) {
  const { message } = App.useApp();
  const [batch, setBatch] = useState<Batch>();
  const [busy, setBusy] = useState(false);
  const [results, setResults] = useState<Result[]>([]);
  const pause = useRef(false);
  const failed = results.filter((r) => r.status === "失败");
  const skipped = results.filter((r) => r.status === "跳过").length;
  const completed = results.length - failed.length;
  async function choose(files: File[]) {
    setBusy(true);
    setResults([]);
    setBatch(undefined);
    try {
      setBatch(await readBatch(files));
    } catch (e) {
      message.error(errorText(e));
    } finally {
      setBusy(false);
    }
  }
  async function run() {
    if (!batch) return;
    setBusy(true);
    pause.current = false;
    const { folder, items } = batch;
    const output = results.filter((r) => r.status !== "失败");
    const done = new Set(output.map((r) => r.name));
    const queue = items.filter((item) => !done.has(item.name));
    setResults([...output]);
    async function next(item: ImportItem) {
      try {
        const { data } = await upload({ folder }, item.categoryId, "", item);
        output.push({ name: item.name, status: data.skipped ? "跳过" : "成功" });
      } catch (e) {
        output.push({ name: item.name, status: "失败", error: errorText(e) });
        if ((e as { status?: number }).status === 401 || e instanceof TypeError) pause.current = true;
      }
    }
    while (queue.length && !pause.current) {
      await Promise.all(queue.splice(0, 3).map(next));
      setResults([...output]);
    }
    setBusy(false);
  }
  function exportReport() {
    const link = document.createElement("a");
    link.href = URL.createObjectURL(new Blob([JSON.stringify(results, null, 2)], { type: "application/json" }));
    link.download = "skill-import.json";
    link.click();
    URL.revokeObjectURL(link.href);
  }
  return (
    <Modal
      open
      title="从仓库批量导入"
      width={650}
      onCancel={() => !busy && onClose()}
      closable={!busy}
      footer={
        <Space wrap>
          <Button disabled={!results.length} onClick={exportReport}>
            导出结果
          </Button>
          <Button disabled={busy} onClick={onClose}>
            关闭
          </Button>
          {busy ? (
            <Button
              onClick={() => {
                pause.current = true;
              }}
            >
              暂停
            </Button>
          ) : (
            <Button type="primary" disabled={!batch || completed === batch.items.length} onClick={run}>
              {failed.length ? "继续并重试失败项" : results.length ? "继续导入" : "开始导入并发布"}
            </Button>
          )}
        </Space>
      }
    >
      <div className="skill-stack">
        <Alert
          type="info"
          showIcon
          message="请选择仓库的 skills 根目录"
          description="按 categories.json 分类并公开发布各技能目录中的文件。隐藏文件、node_modules 和 __MACOSX 会跳过。请确认目录中没有私密文件。同名冲突不会覆盖，重复导入会跳过相同版本。"
        />
        <Picker folder disabled={busy} onFiles={choose} />
        {batch && (
          <>
            <Typography.Text strong>共 {batch.items.length} 个技能，{batch.count} 个文件</Typography.Text>
            <Progress
              percent={Math.floor((results.length * 100) / batch.items.length)}
              status={failed.length ? "exception" : undefined}
            />
            <Space wrap>
              已处理 {results.length} / {batch.items.length}
              <Typography.Text type="success">成功 {completed - skipped}</Typography.Text>
              跳过 {skipped}
              <Typography.Text type="danger">失败 {failed.length}</Typography.Text>
            </Space>
            {!!failed.length && (
              <div className="skill-errors">
                {failed.map((r) => (
                  <div key={r.name}>
                    {r.name} · {r.error}
                  </div>
                ))}
              </div>
            )}
          </>
        )}
      </div>
    </Modal>
  );
}
