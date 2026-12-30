import { request } from "./api";

export type Category = { id: string; label: string };
type Snapshot = {
  name: string;
  summary: string;
  categoryId: string;
  version: string;
  file_count: number;
  size_bytes: number;
};
export type Skill = Snapshot & {
  status: "draft" | "published" | "offline";
  downloads: number;
  protected: boolean;
  source: string;
  revision: string;
  license: string;
  offline_reason: string;
  dirty: boolean;
  current_id: number;
  updated_at: string;
};
export type Version = Snapshot & { id: number; published_at: string };
export type Detail = Skill & {
  files: { path: string; size: number }[];
  current?: Version;
  changes: { path: string; status: string }[] | null;
};
export type SkillList = { items: Skill[]; total: number; categories: Category[] };
export type ImportItem = { name: string; categoryId: string; paths: string[] };
export type Source = { zip: File } | { folder: Map<string, File> };
export const root = "/admin/skills";
export const skillURL = (name: string) => root + "/" + name;
export function downloadURL(name: string, id = 0) {
  return "/backend-api" + skillURL(name) + "/download?id=" + id;
}
export const errorText = (e: unknown) => (e instanceof Error ? e.message : "操作失败");

export function change(name: string, action: string, body: object = {}) {
  return request(skillURL(name) + "/" + action, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
}

export function folderFiles(files: File[]) {
  const folder = new Map<string, File>();
  for (const file of files) {
    const parts = file.webkitRelativePath.split("/").slice(1);
    if (!parts.length || parts.some((p) => p.startsWith(".") || p === "__MACOSX" || p === "node_modules")) continue;
    const path = parts.join("/");
    if (folder.has(path)) throw new Error("重复路径 " + path);
    folder.set(path, file);
  }
  return folder;
}

export function upload(source: Source, categoryId: string, name = "", item?: ImportItem) {
  const body = new FormData();
  body.set("categoryId", categoryId);
  if ("zip" in source) body.set("file", source.zip);
  else {
    if (item) body.set("name", item.name);
    for (const path of item?.paths ?? source.folder.keys()) {
      const file = source.folder.get(item ? item.name + "/" + path : path);
      if (!file) throw new Error("缺少 " + path);
      body.append("path", path);
      body.append("file", file);
    }
  }
  const url = item ? root + "/import" : name ? skillURL(name) + "/upload" : root;
  return request<{ name: string; skipped: boolean }>(url, { method: "POST", body });
}

export async function readBatch(files: File[]) {
  const folder = folderFiles(files);
  const definitions = folder.get("categories.json");
  if (!definitions) throw new Error("请选择包含 categories.json 的整个 skills 文件夹");
  const groups = JSON.parse(await definitions.text());
  if (!Array.isArray(groups)) throw new Error("categories.json 需要包含分类数组");
  const entries = new Map<string, ImportItem>();
  for (const group of groups) {
    if (typeof group?.id !== "string" || !Array.isArray(group.skills)) throw new Error("分类信息不完整");
    for (const name of group.skills) {
      if (typeof name !== "string" || !/^[a-z0-9][a-z0-9-]{0,62}[a-z0-9]$/.test(name)) throw new Error("技能名称无效");
      if (entries.has(name)) throw new Error(name + " 重复归类");
      entries.set(name, { name, categoryId: group.id, paths: [] });
    }
  }
  let count = 0;
  for (const path of folder.keys()) {
    const split = path.indexOf("/");
    if (split < 0) continue;
    const name = path.slice(0, split);
    const entry = entries.get(name);
    if (!entry) throw new Error(name + " 未在 categories.json 中归类");
    entry.paths.push(path.slice(split + 1));
    count++;
  }
  const items = Array.from(entries.values());
  if (!items.length) throw new Error("分类清单中没有技能");
  for (const item of items) {
    if (!item.paths.includes("SKILL.md")) throw new Error("缺少 " + item.name + "/SKILL.md");
  }
  return { folder, items, count };
}
