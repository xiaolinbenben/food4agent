import { createContext, useContext, useEffect, useState } from "react";
export const repoUrl = "https://github.com/xiaolinbenben/food4agent";
export const siteOrigin = "https://food4agent.com";

export type SkillEntry = {
  downloads: number;
  name: string;
  summary: string;
  categoryId: string;
};

export type SkillCategory = {
  id: string;
  label: string;
  count?: number;
};

export type Catalog = {
  skills: SkillEntry[];
  categories: SkillCategory[];
  pagination?: {
    page: number;
    pageSize: number;
    pageCount: number;
    total: number;
  };
};
export const CatalogContext = createContext<Catalog>({ skills: [], categories: [] });
export const useCatalog = () => useContext(CatalogContext);

export function usePresets() {
  const [items, setItems] = useState<SkillCategory[]>([]);
  useEffect(() => {
    const abort = new AbortController();
    fetch("/backend-api/skill-categories", { signal: abort.signal })
      .then(response => response.json())
      .then(body => { if (body.success) setItems(body.data); })
      .catch(() => {});
    return () => abort.abort();
  }, []);
  return items;
}

export function siteSkillUrl(name: string) {
  return `${siteOrigin}/skills/${name}`;
}
