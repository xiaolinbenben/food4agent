import { createRoot } from "react-dom/client";
import { SiteHeader } from "@/components/brand-logo";

createRoot(document.getElementById("wiki-header")!).render(<SiteHeader />);
