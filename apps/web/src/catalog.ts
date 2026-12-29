import { categories as skillCategories, skills as skillCatalog } from "virtual:food4agent-skills";

export const repoUrl = "https://github.com/xiaolinbenben/food4agent";
export const siteOrigin = "https://food4agent.com";

export type SkillEntry = {
  name: string;
  summary: string;
  categoryId: string;
};

export type SkillCategory = {
  id: string;
  label: string;
};

export const skills: SkillEntry[] = skillCatalog;
export const categories: SkillCategory[] = skillCategories;

export function siteSkillUrl(name: string) {
  return `${siteOrigin}/skills/${name}`;
}
